package terminal

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

func (l *shellLog) document(theme kit.Theme, title, status string, live bool) readerDocument {
	doc := readerDocument{Title: "Output" + format.Separator + title, Detail: status, live: live}
	if lines := l.snapshot(); len(lines) > 0 {
		doc.Detail += format.Separator + countedNoun(len(lines), "line")
		doc.body = kit.NewCode(lines)
	} else if live {
		doc.body = kit.NewParagraph("Waiting for command output…", theme.Muted)
	} else {
		doc.body = kit.NewParagraph("No command output.", theme.Muted)
	}
	return doc
}

func shellStatus(state protocol.ShellState, exitCode *int, signal string) string {
	if signal != "" {
		return "stopped" + format.Separator + statusLineText(signal)
	}
	if exitCode != nil {
		return fmt.Sprintf("exit %d", *exitCode)
	}
	return string(state)
}

// The log stream ends on exit. A different client can still release the
// handle while this reader is open, including during confirmation.
func (a *app) checkRetainedLog(shells []protocol.Shell) {
	r := a.reader
	shell := r.shell
	if shell == nil || shell.output == nil || shell.output.shellAction != releaseShell {
		return
	}
	if slices.ContainsFunc(shells, func(sh protocol.Shell) bool { return sh.ID == shell.ref.ShellID }) {
		return
	}
	shell.output.shellAction = ""
	shell.output.Detail = "released · " + shell.output.Detail
	if r.pane.mode == readerOutput {
		r.whenUnselected(r.refreshSource)
	}
}

type shellReading struct {
	ref           protocol.ShellKey
	output        *readerDocument
	details       readerDocument
	cancelDetails context.CancelFunc
}

func (a *app) openShell(sh protocol.Shell) {
	title := statusLineText(sh.Title)
	r := a.reader
	loading := readerDocument{Title: "Output" + format.Separator + title, Detail: "loading", live: true,
		body: kit.NewParagraph("Reading command output…", r.pane.theme.Muted)}
	r.open(nil, loading)
	r.pane.mode = readerOutput
	r.pane.backToShells = func() {
		r.dismiss()
		a.reopenShells()
	}
	r.pane.metadata = printableSource(sh.Title)
	r.pane.scroll.ToBottom()
	a.enableReaderQuotes()
	a.followShell(sh.ID, title)
	r.shell.output = &loading
	r.shell.details = readerDocument{
		Title: "Shell " + sh.ID, alternate: "output",
		Sections: []toolSection{
			{Title: "Command", Text: "Loading…"},
			{Title: "Run", Text: sh.RunID, Style: toolSectionCode},
			{Title: "Item", Text: sh.ItemID, Style: toolSectionCode},
		},
	}
	r.enableAlternate(readerOutput)
	key := a.lifecycle.state.current.Key()
	shell := r.shell
	ctx, cancel := context.WithCancel(a.operations.ctx)
	shell.cancelDetails = cancel
	a.tasks.lookup(ctx, func(ctx context.Context) (string, error) {
		return a.runtime.ReadShellCommand(ctx, key, sh)
	}, func(command string, err error) {
		if r.shell != shell {
			return
		}
		section := toolSection{Title: "Command", Text: printableSource(command), Language: codeLanguageBash}
		if err != nil {
			section = toolSection{Title: "Command unavailable", Text: printableSource(err.Error())}
		}
		shell.details.Sections[0] = section
		if r.pane.mode != readerOutput {
			r.whenUnselected(r.refreshSource)
		}
	})
}

func (r *readerSurface) followRetainedCommand() {
	if tool, ok := r.source.content.(*toolBlock); ok {
		if call := tool.retainedCommand(); call != nil {
			r.followShell(call.OutputPage.ShellID, statusLineText(cmp.Or(call.Summary, call.Command)))
		}
	}
}

func (a *app) followShell(id, title string) {
	shell := &shellReading{ref: protocol.ShellKey{SessionID: a.lifecycle.state.current.ID, ShellID: id}}
	r := a.reader
	r.shell = shell
	theme := a.appearance.theme
	log := shellLog{decoder: text.Decoder{Base: theme.Text}}
	// A same-session refresh retires Run observers, even when this reader
	// stays open. Closing or replacing its document cancels this observation.
	a.operations.Go(r.documentOperation, func(ctx context.Context, lease *operationLease) {
		request := protocol.WatchShellRequest{ShellKey: shell.ref}
		failures := 0
		for ctx.Err() == nil {
			var disconnected bool
			for output, readErr := range a.runtime.FollowSessionShell(ctx, request) {
				err := a.tasks.deliver(ctx, func() {
					if a.operations.Current(lease) && r.shell == shell {
						r.receiveShellOutput(&log, title, output, readErr)
						a.confirm.withdrawUnavailable()
					}
				})
				if err != nil {
					return
				}
				if readErr != nil {
					disconnected = retry.IsReconnectable(readErr)
					break
				}
				if output.Next != request.Offset {
					failures = 0
				}
				request.Offset = output.Next
			}
			if !disconnected {
				return
			}
			failures++
			if runtimeRecoveryBackoff.Wait(ctx, failures) != nil {
				return
			}
		}
	})
}

func (r *readerSurface) receiveShellOutput(log *shellLog, title string, page conversation.ShellOutput, err error) {
	live := err == nil && page.Exit == nil
	reconnecting := retry.IsReconnectable(err)
	log.append(page.Text, !page.HasMore && !live && !reconnecting)
	// Publish at the live edge. A partial batch would rewind a reader at
	// handoff and could offer Stop on a command that already finished.
	if page.HasMore {
		return
	}
	status := "background · running"
	if exit := page.Exit; exit != nil {
		status = shellStatus(exit.State, exit.ExitCode, exit.Signal)
	}
	switch {
	case reconnecting:
		status = "reconnecting"
	case errors.Is(err, protocol.ErrOutputReleased):
		status = "retained log unavailable"
	case err != nil:
		status = "read failed · " + statusLineText(err.Error())
	case page.Exit != nil && page.Exit.Problem != nil:
		status = "incomplete · " + statusLineText(page.Exit.Problem.Message)
	}
	doc := log.document(r.pane.theme, title, status, live)
	switch {
	case err != nil && r.source != nil && len(log.lines) == 0:
		// The recorded page outlives a released handle or a Runtime restart.
		doc = r.source.readerTarget(r.pane.content.Layout().Width(), readerOutput).readerDocument()
		doc.Detail = "recorded page · " + status
	case page.Exit != nil:
		doc.shellAction = releaseShell
	case live:
		doc.shellAction = stopShell
	}
	doc.alternate = "details"
	r.shell.output = &doc
	if r.pane.mode == readerOutput {
		r.whenUnselected(r.refreshSource)
	}
}

// The exit stream may enable release before the stop receipt arrives.
// Only another control of the same kind on the same Shell competes.
func shellControlSlot(ref protocol.ShellKey, action keymap.Action) operationSlot {
	if action == releaseShell {
		return shellReleaseOperation.forTarget(ref.ShellID)
	}
	return shellStopOperation.forTarget(ref.ShellID)
}

func (a *app) confirmShell(action keymap.Action) {
	r, d := a.reader, a.shellPicker
	var ref protocol.ShellKey
	var available func() bool
	dialog, problem := r.dialog, r.pane.RefreshFailed
	if d.dialog.Foreground() {
		sh, ok := d.picker.List().PresentedCurrent()
		if !ok || shellAction(sh) != action {
			return
		}
		ref = protocol.ShellKey{SessionID: a.lifecycle.state.current.ID, ShellID: sh.ID}
		dialog, problem = d.dialog, d.dialog.SetDescription
		available = func() bool {
			selected, ok := d.picker.List().Current()
			return ok && selected.ID == ref.ShellID && shellAction(selected) == action
		}
	} else {
		shell := r.shell
		if shell == nil {
			return
		}
		ref = shell.ref
		available = func() bool {
			return r.shell == shell && r.pane.mode == readerOutput && shell.output != nil && shell.output.shellAction == action
		}
	}
	showing := dialog.Presentation()
	current := func() bool { return showing.Valid() && available() }
	if !current() || !dialog.Foreground() {
		return
	}
	// Resolve the command from the live handle, never from imported history.
	check := func(ctx context.Context) (protocol.Shell, error) {
		shells, err := a.runtime.ListSessionShells(ctx, ref.SessionID)
		if err != nil {
			return protocol.Shell{}, err
		}
		for _, sh := range shells {
			if sh.ID == ref.ShellID && shellAction(sh) == action {
				return sh, nil
			}
		}
		return protocol.Shell{}, errors.New("shell state changed · reopen /shells")
	}
	slot := shellControlSlot(ref, action)
	if !a.tasks.session(slot, check, func(sh protocol.Shell, err error) {
		if !current() || !dialog.Foreground() {
			return
		}
		if err != nil {
			problem("check shell: " + statusLineText(err.Error()))
			return
		}
		detail := sh.ID + "\n" + sh.RunID + "\n\n" + printableSource(sh.Title)
		title, question, label := "Stop background shell", "Stop this process and keep its log?", "Stop process"
		if action == releaseShell {
			title, question, label = "Release shell log", "Discard the retained log for all clients?", "Release log"
		}
		a.confirm.askWhile(title, question, label, detail, current, func() {
			a.controlShell(ref, sh.Version, action)
		})
	}) {
		problem(slot.busy().Error())
	}
}

func (a *app) controlShell(ref protocol.ShellKey, version string, action keymap.Action) {
	run := func(ctx context.Context) (struct{}, error) {
		switch action {
		case stopShell:
			return struct{}{}, a.runtime.StopSessionShell(ctx, ref)
		case releaseShell:
			return struct{}{}, a.runtime.ReleaseSessionShell(ctx, protocol.ReleaseShellRequest{ShellKey: ref, Version: version})
		default:
			return struct{}{}, errors.New("unknown shell action")
		}
	}
	reading := func() bool { return a.reader.shell != nil && a.reader.shell.ref == ref }
	problem := func(message string) {
		if reading() {
			a.reader.pane.RefreshFailed(message)
		} else if a.shellPicker.dialog.Open() {
			a.shellPicker.dialog.SetDescription(message)
		}
		a.message(message)
	}
	slot := shellControlSlot(ref, action)
	if !a.tasks.session(slot, run, func(_ struct{}, err error) {
		if err != nil {
			problem(string(action) + ": " + statusLineText(err.Error()))
			return
		}
		if action == releaseShell {
			if reading() {
				a.reader.dismiss()
			}
			a.message("released shell log")
		}
	}) {
		problem(slot.busy().Error())
	}
}

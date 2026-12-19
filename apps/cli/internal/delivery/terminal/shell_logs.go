package terminal

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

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

func shellStatus(exit *protocol.ShellExit) string {
	if exit == nil {
		return "running"
	}
	label := fmt.Sprintf("exit %d", exit.Code)
	if exit.Killed {
		label = "stopped"
	}
	return label + format.Separator + format.Duration(time.Duration(exit.DurationMillis)*time.Millisecond)
}

// The log stream ends on exit. A different client can still release the
// handle while this reader is open, including during confirmation.
func (a *app) checkRetainedLog(shells []protocol.SessionShell) {
	r := a.reader
	shell := r.shell
	if shell == nil || shell.output == nil || shell.output.shellAction != releaseShell {
		return
	}
	if slices.ContainsFunc(shells, func(sh protocol.SessionShell) bool { return sh.ID == shell.ref.ShellID }) {
		return
	}
	shell.output.shellAction = ""
	shell.output.Detail = "released · " + shell.output.Detail
	if r.pane.mode == readerOutput {
		r.whenUnselected(r.refreshSource)
	}
}

type shellReading struct {
	ref     protocol.SessionShellRequest
	output  *readerDocument
	details readerDocument
}

func (a *app) openShell(sh protocol.SessionShell) {
	title := "$ " + statusLineText(sh.Command)
	r := a.reader
	loading := readerDocument{Title: "Output" + format.Separator + title, Detail: "loading", live: true,
		body: kit.NewParagraph("Reading command output…", r.pane.theme.Muted)}
	r.open(nil, loading)
	r.pane.mode = readerOutput
	r.pane.backToShells = func() {
		r.dismiss()
		a.reopenShells()
	}
	r.pane.metadata = printableSource(sh.Command)
	r.pane.scroll.ToBottom()
	a.enableReaderQuotes()
	a.followShell(sh.ID, title)
	r.shell.output = &loading
	r.shell.details = readerDocument{
		Title: "Shell " + sh.ID, alternate: "output",
		Sections: []toolSection{
			{Title: "Command", Text: printableSource(sh.Command), Style: toolSectionCode, Language: codeLanguageBash},
			{Title: "Directory", Text: printableSource(sh.Directory), Style: toolSectionCode},
			{Title: "Started", Text: sh.StartedAt.Format(time.RFC3339), Style: toolSectionCode},
		},
	}
	r.enableAlternate(readerOutput)
}

func (r *readerSurface) followRetainedCommand() {
	if tool, ok := r.source.content.(*toolBlock); ok {
		if call := tool.retainedCommand(); call != nil {
			r.followShell(call.OutputPage.ShellID, statusLineText(cmp.Or(call.Summary, call.Command)))
		}
	}
}

func (a *app) followShell(id, title string) {
	shell := &shellReading{ref: protocol.SessionShellRequest{SessionID: a.lifecycle.state.current.ID, ShellID: id}}
	r := a.reader
	r.shell = shell
	theme := a.appearance.theme
	log := shellLog{decoder: text.Decoder{Base: theme.Text}}
	// A same-session refresh retires Run observers, even when this reader
	// stays open. Closing or replacing its document cancels this observation.
	a.operations.Go(r.documentOperation, func(ctx context.Context, lease *operationLease) {
		request := protocol.ReadSessionShellRequest{SessionShellRequest: shell.ref}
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
				if output.NextOffset > request.Offset {
					failures = 0
				}
				request.Offset = output.NextOffset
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
	live := err == nil && page.Exit == nil && !page.Dropped && page.Issue == ""
	reconnecting := retry.IsReconnectable(err)
	log.append(page.Text, !page.HasMore && !live && !reconnecting)
	// Publish at the live edge. A partial batch would rewind a reader at
	// handoff and could offer Stop on a command that already finished.
	if page.HasMore {
		return
	}
	status := shellStatus(page.Exit)
	switch {
	case reconnecting:
		status = "reconnecting"
	case errors.Is(err, protocol.ErrShellNotFound):
		status = "retained log unavailable"
	case err != nil:
		status = "read failed · " + statusLineText(err.Error())
	case page.Issue != "":
		status = "incomplete · " + statusLineText(page.Issue)
	case page.Dropped:
		status = "incomplete · " + status
	case live:
		status = "background · running"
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

func (a *app) confirmShell(action keymap.Action) {
	r, d := a.reader, a.shellPicker
	var ref protocol.SessionShellRequest
	var available func() bool
	dialog, problem := r.dialog, r.pane.RefreshFailed
	if d.dialog.Foreground() {
		sh, ok := d.picker.Filter().PresentedCurrent()
		if !ok || shellAction(sh) != action {
			return
		}
		ref = protocol.SessionShellRequest{SessionID: a.lifecycle.state.current.ID, ShellID: sh.ID}
		dialog, problem = d.dialog, d.dialog.SetDescription
		available = func() bool {
			selected, ok := d.picker.Current()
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
	check := func(ctx context.Context) (protocol.SessionShell, error) {
		shells, err := a.runtime.ListSessionShells(ctx, ref.SessionID)
		if err != nil {
			return protocol.SessionShell{}, err
		}
		for _, sh := range shells {
			if sh.ID == ref.ShellID && shellAction(sh) == action {
				return sh, nil
			}
		}
		return protocol.SessionShell{}, errors.New("shell state changed · reopen /shells")
	}
	if !a.tasks.session(shellControlOperation, check, func(sh protocol.SessionShell, err error) {
		if !current() || !dialog.Foreground() {
			return
		}
		if err != nil {
			problem("check shell: " + statusLineText(err.Error()))
			return
		}
		detail := sh.ID + "\n" + statusLineText(sh.Directory) + "\n\n$ " + printableSource(sh.Command)
		title, question, label := "Stop background shell", "Stop this process and keep its log?", "Stop process"
		if action == releaseShell {
			title, question, label = "Release shell log", "Discard the retained log for all clients?", "Release log"
		}
		a.confirm.askWhile(title, question, label, detail, current, func() {
			a.controlShell(ref, action)
		})
	}) {
		problem(shellControlOperation.busy().Error())
	}
}

func (a *app) controlShell(ref protocol.SessionShellRequest, action keymap.Action) {
	run := func(ctx context.Context) (struct{}, error) {
		switch action {
		case stopShell:
			return struct{}{}, a.runtime.StopSessionShell(ctx, ref)
		case releaseShell:
			return struct{}{}, a.runtime.ReleaseSessionShell(ctx, ref)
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
	if !a.tasks.session(shellControlOperation, run, func(_ struct{}, err error) {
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
		problem(shellControlOperation.busy().Error())
	}
}

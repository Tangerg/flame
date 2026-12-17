package terminal

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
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

const shellPickerTitle = "Session shells"

func (a *app) newShellPicker() *pickerDialog[protocol.SessionShell] {
	theme, glyphs := a.appearance.theme, a.appearance.glyphs
	d := newPickerDialog(pickerDialogConfig[protocol.SessionShell]{
		stack: &a.stack, theme: theme, glyphs: glyphs,
		title: shellPickerTitle, search: "search commands or shell IDs", where: layout.Placement{Width: standardDialogWidth, Height: 14},
		label: func(sh protocol.SessionShell) string {
			return shellStatus(sh.Exit) + format.Separator + "$ " + statusLineText(sh.Command)
		},
		detail: func(sh protocol.SessionShell) string { return sh.ID },
		same:   func(left, right protocol.SessionShell) bool { return left.ID == right.ID },
		preview: func(sh protocol.SessionShell) []text.Line {
			duration := shellStatus(sh.Exit)
			if sh.Exit == nil && !sh.StartedAt.IsZero() {
				duration += " " + max(time.Since(sh.StartedAt), 0).Truncate(time.Second).String()
			}
			return []text.Line{
				text.Of(duration+format.Separator+sh.ID, theme.Muted),
				text.Of(statusLineText(sh.Directory), theme.Text),
				text.Of("$ "+statusLineText(sh.Command), theme.Strong),
			}
		},
		choose:    a.openShell,
		dismissed: func() { a.operations.Cancel(pickerCatalogOperation) },
	})
	d.picker.indicator = func(sh protocol.SessionShell) text.Line {
		style := theme.Success
		switch {
		case sh.Exit == nil:
			style = theme.Info
		case sh.Exit.Killed:
			style = theme.Warning
		case sh.Exit.Code != 0:
			style = theme.Danger
		}
		return text.Of(glyphs.Taken+" ", style)
	}
	d.picker.empty = func() string { return "Reading session shells" + glyphs.Ellipsis }
	d.picker.hint = "· enter read log · esc close"
	return d
}

func (a *app) showShells() {
	sessionID := a.lifecycle.state.current.ID
	if sessionID == "" {
		a.message("no session shells yet")
		return
	}
	d := a.shellPicker
	d.dialog.SetTitle(shellPickerTitle)
	d.show(nil)
	a.operations.Go(pickerCatalogOperation, func(ctx context.Context, lease *operationLease) {
		for ctx.Err() == nil {
			shells, err := a.runtime.ListSessionShells(ctx, sessionID)
			slices.SortStableFunc(shells, func(x, y protocol.SessionShell) int {
				if (x.Exit == nil) == (y.Exit == nil) {
					return y.StartedAt.Compare(x.StartedAt)
				}
				if x.Exit == nil {
					return -1
				}
				return 1
			})
			running := 0
			for running < len(shells) && shells[running].Exit == nil {
				running++
			}
			delivery := a.tasks.deliver(ctx, func() {
				if !a.operations.Current(lease) || !d.dialog.Open() {
					return
				}
				if err != nil || len(shells) == 0 {
					d.dialog.Dismiss()
					if err != nil {
						a.message("list session shells: " + err.Error())
					} else {
						a.message("no retained shells in this session")
					}
					return
				}
				d.dialog.SetTitle(fmt.Sprintf("%s · %d running · %d done", shellPickerTitle, running, len(shells)-running))
				d.picker.SetItems(shells)
			})
			if delivery != nil || err != nil || running == 0 {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	})
}

type shellReading struct {
	ref     protocol.SessionShellRequest
	output  *readerDocument
	details readerDocument
}

func (a *app) openShell(sh protocol.SessionShell) {
	title := "$ " + statusLineText(sh.Command)
	r := a.reader
	r.open(nil, readerDocument{Title: "Output" + format.Separator + title, Detail: "loading", live: true,
		body: kit.NewParagraph("Reading command output…", r.pane.theme.Muted)})
	r.mode = readerOutput
	r.pane.metadata = printableSource(sh.Command)
	r.pane.scroll.ToBottom()
	a.enableReaderQuotes()
	a.followShell(sh.ID, title)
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
	a.operations.Go(readerDocumentOperation, func(ctx context.Context, lease *operationLease) {
		for output, readErr := range a.runtime.FollowSessionShell(ctx, shell.ref) {
			err := a.tasks.deliver(ctx, func() {
				if !a.operations.Current(lease) || r.shell != shell {
					return
				}
				r.receiveShellOutput(&log, title, output, readErr)
				a.confirm.withdrawUnavailable()
			})
			if err != nil {
				return
			}
		}
	})
}

func (r *readerSurface) receiveShellOutput(log *shellLog, title string, page conversation.ShellOutput, err error) {
	live := err == nil && page.Exit == nil && !page.Dropped && page.Issue == ""
	log.append(page.Text, !page.HasMore && !live)
	// Publish at the live edge. A partial batch would rewind a reader at
	// handoff and could offer Stop on a command that already finished.
	if page.HasMore {
		return
	}
	status := shellStatus(page.Exit)
	switch {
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
	if r.mode == readerOutput {
		r.whenUnselected(r.refreshSource)
	}
}

func (a *app) confirmShell(action keymap.Action) {
	r := a.reader
	shell := r.shell
	current := func() bool {
		return shell != nil && r.shell == shell && r.mode == readerOutput && shell.output != nil && shell.output.shellAction == action
	}
	if !current() {
		return
	}
	// Resolve the command from the live handle, never from imported history.
	check := func(ctx context.Context) (protocol.SessionShell, error) {
		shells, err := a.runtime.ListSessionShells(ctx, shell.ref.SessionID)
		if err != nil {
			return protocol.SessionShell{}, err
		}
		for _, sh := range shells {
			if sh.ID == shell.ref.ShellID && (sh.Exit == nil) == (action == stopShell) {
				return sh, nil
			}
		}
		return protocol.SessionShell{}, errors.New("shell state changed · reopen /shells")
	}
	if !a.tasks.session(shellControlOperation, check, func(sh protocol.SessionShell, err error) {
		if !current() || !r.dialog.Foreground() {
			return
		}
		if err != nil {
			r.pane.RefreshFailed("check shell: " + statusLineText(err.Error()))
			return
		}
		detail := sh.ID + "\n" + statusLineText(sh.Directory) + "\n\n$ " + printableSource(sh.Command)
		title, question, label := "Stop background shell", "Stop this process and keep its log?", "Stop process"
		if action == releaseShell {
			title, question, label = "Release shell log", "Discard the retained log for all clients?", "Release log"
		}
		a.confirm.askWhile(title, question, label, detail, current, func() {
			a.controlShell(shell, action)
		})
	}) {
		r.pane.RefreshFailed(shellControlOperation.busy().Error())
	}
}

func (a *app) controlShell(shell *shellReading, action keymap.Action) {
	run := func(ctx context.Context) (struct{}, error) {
		switch action {
		case stopShell:
			return struct{}{}, a.runtime.StopSessionShell(ctx, shell.ref)
		case releaseShell:
			return struct{}{}, a.runtime.ReleaseSessionShell(ctx, shell.ref)
		default:
			return struct{}{}, errors.New("unknown shell action")
		}
	}
	if !a.tasks.session(shellControlOperation, run, func(_ struct{}, err error) {
		if err != nil {
			message := string(action) + ": " + statusLineText(err.Error())
			if a.reader.shell == shell {
				a.reader.pane.RefreshFailed(message)
			}
			a.message(message)
			return
		}
		if action == releaseShell {
			if a.reader.shell == shell {
				a.reader.dismiss()
			}
			a.message("released shell log")
		}
	}) {
		a.reader.pane.RefreshFailed(shellControlOperation.busy().Error())
	}
}

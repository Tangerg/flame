package terminal

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// Completed lines never change. The decoder owns the progress line and
// any unfinished escape sequence until the next chunk arrives.
type shellLog struct {
	decoder text.Decoder
	lines   []text.Line
}

func (l *shellLog) append(chunk string, final bool) {
	lines, err := l.decoder.Feed(chunk)
	if err != nil {
		panic(err) // The decoder has no line limits and cannot refuse input.
	}
	l.lines = append(l.lines, lines...)
	if final {
		tail, err := l.decoder.Flush()
		if err != nil {
			panic(err)
		}
		l.lines = append(l.lines, tail...)
	}
}

func (l *shellLog) snapshot() []text.Line {
	if l == nil {
		return nil
	}
	if open := l.decoder.Open(); len(open) != 0 {
		return append(l.lines, open)
	}
	return l.lines
}

func (l *shellLog) document(theme kit.Theme, title, status string, live bool) readerDocument {
	doc := readerDocument{Title: "Output" + format.Separator + title, Detail: status, live: live}
	if lines := l.snapshot(); len(lines) > 0 {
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

func (a *app) newShellPicker() *pickerDialog[protocol.SessionShell] {
	return newPickerDialog(pickerDialogConfig[protocol.SessionShell]{
		stack: &a.stack, theme: a.appearance.theme, glyphs: a.appearance.glyphs,
		title: "Session shells", search: "search commands", where: layout.Placement{Width: wideDialogWidth, Height: standardDialogHeight},
		label: func(sh protocol.SessionShell) string {
			return shellStatus(sh.Exit) + format.Separator + "$ " + statusLineText(sh.Command)
		},
		detail: func(sh protocol.SessionShell) string { return sh.ID },
		preview: func(sh protocol.SessionShell) []text.Line {
			return []text.Line{
				text.Of(sh.ID+format.Separator+compactRelativeAge(sh.StartedAt), a.appearance.theme.Muted),
				text.Of(statusLineText(sh.Directory), a.appearance.theme.Text),
			}
		},
		choose: a.followShell,
	})
}

func (a *app) showShells() {
	sessionID := a.lifecycle.state.current.ID
	if sessionID == "" {
		a.message("no session shells yet")
		return
	}
	a.tasks.session(readerDocumentOperation, func(ctx context.Context) ([]protocol.SessionShell, error) {
		return a.runtime.ListSessionShells(ctx, sessionID)
	}, func(shells []protocol.SessionShell, err error) {
		if err != nil {
			a.message("list session shells: " + err.Error())
			return
		}
		if len(shells) == 0 {
			a.message("no retained shells in this session")
			return
		}
		slices.SortStableFunc(shells, func(x, y protocol.SessionShell) int {
			if (x.Exit == nil) == (y.Exit == nil) {
				return y.StartedAt.Compare(x.StartedAt)
			}
			if x.Exit == nil {
				return -1
			}
			return 1
		})
		a.shellPicker.show(shells)
	})
}

func (a *app) followShell(sh protocol.SessionShell) {
	ref := protocol.SessionShellRequest{SessionID: a.lifecycle.state.current.ID, ShellID: sh.ID}
	query := &readerQuery{status: "reading shell " + sh.ID}
	theme := a.appearance.theme
	log := shellLog{decoder: text.Decoder{Base: theme.Text}}
	title := "$ " + statusLineText(sh.Command)
	r := a.reader
	r.open(query, log.document(theme, title, "loading", true))
	r.pane.metadata = printableSource(sh.Command)
	r.pane.scroll.ToBottom()
	a.operations.GoSession(readerDocumentOperation, func(ctx context.Context, lease *operationLease) {
		for output, readErr := range a.runtime.FollowSessionShell(ctx, ref) {
			err := a.tasks.deliver(ctx, func() {
				if !a.operations.Current(lease) || !r.showing(query) {
					return
				}
				status := shellStatus(output.Exit)
				live := readErr == nil && output.Exit == nil && !output.Dropped && output.Issue == ""
				switch {
				case readErr != nil:
					status = "read failed · " + statusLineText(readErr.Error())
				case output.Issue != "":
					status = "incomplete · " + statusLineText(output.Issue)
				case output.Dropped:
					status = "incomplete · " + status
				}
				log.append(output.Text, !live)
				r.whenUnselected(func() {
					r.update(query, log.document(theme, title, status, live))
				})
			})
			if err != nil {
				return
			}
		}
	})
}

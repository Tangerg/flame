package terminal

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

type sessionBrowser struct {
	pane                  *sessionCenterPane
	dialog                modal
	renameDialog          *control.Dialog
	openings              *control.PickerDialog[authoring.Prompt]
	worktrees             *control.PickerDialog[worktreeChoice]
	review                *interruptPrompts
	catalogIntent         sessionCatalogIntent
	catalogRefreshPending bool
	deliveries            map[string]*agentDelivery
	promptDrafts          map[string]promptDraft
	away                  awaySessions
	agentDrafts           map[agentTarget]base.EditorSnapshot
	agentEdits            *base.EditSession

	runtime      Runtime
	workbench    *workbench.Store
	session      *sessionState
	tasks        taskRunner
	stack        *control.Stack
	confirm      *confirmPrompt
	theme        kit.Theme
	clipboard    program.Clipboard
	presentation func() blockPresentation

	notices  control.Notices
	switchTo func(string)
	// A nil update refreshes the count without another notification.
	awaited func(*protocol.SessionCard)
}

func (b *sessionBrowser) showCatalog(dashboard *agentDashboard) {
	if b.dialog != nil && b.dialog.Open() || b.tasks.operations.Active(sessionCatalogOperation) {
		return
	}
	pane := &sessionCenterPane{
		theme: b.theme, keys: sessionKeys(), currentID: b.session.Info.ID, dashboard: dashboard,
		queue: b.workbench.Queue(), needsInput: b.needsInput, unsent: b.unsent,
		untouched: b.untouched, rowsChanged: b.refreshPreview, dismiss: b.dismissCatalog,
		loadMore: b.loadMoreSessions, toggleFavorite: b.toggleSessionFavorite, rename: b.openSessionRename, delete: b.openSessionDelete,
	}
	b.pane = pane
	rows := pane.rows(func(session conversation.Card) {
		b.dismissCatalog()
		b.switchTo(session.ID)
	})
	if dashboard != nil {
		pane.picker = control.NewPicker(b.theme, rows)
		b.dialog = b.stack.Page(base.DialogConfig{Title: dashboardTitle, Content: pane.page(b.stack, func() bool { return b.dialog.Foreground() }), Dismissed: b.stopCatalogReads})
	} else {
		rows.Preview = func(row sessionRow, width int) kit.Stack { return pane.caption(*row.card, width) }
		rows.PreviewRows = sessionPreviewRows
		sessions := control.NewPickerDialog(control.PickerDialogConfig[sessionRow]{
			PickerConfig: rows, Stack: b.stack, Title: "Sessions", Verb: control.Always[sessionRow]("open"),
			Hints: pane.hints, Keys: pane.keys, Do: pane.act, Dismissed: b.stopCatalogReads,
		})
		pane.picker, pane.sheet, b.dialog = sessions.Picker, sessions.Dialog, sessions.Dialog
	}
	pane.watch()
	b.loadSessionCatalog(openSessionCatalog)
}

// untouched sessions were opened and left without a word, like most that a
// terminal starts with. Without a current session, one of them can be its
// replacement.
func (b *sessionBrowser) untouched(session conversation.Card) bool {
	if b.session.missing || session.LastRoot != nil || session.Title != "" || session.Preferences.Favorite || session.Activity != protocol.SessionStatusIdle ||
		session.ID == b.session.Info.ID || b.deliveries[session.ID] != nil {
		return false
	}
	_, drafted := b.workbench.Draft(session.ID)
	return !drafted && b.workbench.Queue().WaitingCount(session.ID) == 0
}

// unsent is the draft that waits in a session. That of the current one is on
// the page.
func (b *sessionBrowser) unsent(id string) authoring.Message {
	if id == b.session.Info.ID {
		return authoring.Message{}
	}
	draft, _ := b.workbench.Draft(id)
	return draft.Message
}

func (b *sessionBrowser) dismiss() {
	b.closeAgentReview()
	if b.worktrees != nil {
		b.worktrees.Dialog.Dismiss()
		b.worktrees = nil
	}
	if b.openings != nil {
		b.openings.Dialog.Dismiss()
		b.openings = nil
	}
	b.dismissCatalog()
	if b.renameDialog != nil {
		b.renameDialog.Dismiss()
		b.renameDialog = nil
	}
}

func (b *sessionBrowser) Tell(message string) { b.place().Tell(message) }

func (b *sessionBrowser) Warn(message string) { b.place().Warn(message) }

func (b *sessionBrowser) place() control.Notices {
	if b.dialog != nil && b.dialog.Open() {
		return b.pane
	}
	return b.notices
}

func (b *sessionBrowser) toggleSessionFavorite(session conversation.Card) {
	request := protocol.SetFavoriteRequest{SessionID: session.ID, Preferences: session.Preferences}
	request.Favorite = !request.Favorite
	b.updateSessionFromCenter(sessionFavoriteOperation.forTarget(session.ID), func(ctx context.Context) (protocol.Preferences, error) {
		return b.runtime.SetFavorite(ctx, request)
	}, "change the favorite", nil)
}

func (b *sessionBrowser) renameFromCenter(session conversation.Card, title string, settled func(error)) bool {
	return b.updateSessionFromCenter(sessionTitleOperation.forTarget(session.ID), func(ctx context.Context) (protocol.Session, error) {
		return b.runtime.UpdateSession(ctx, conversation.UpdateSession{
			SessionID: session.ID, Title: &title, Version: session.Version,
		})
	}, "rename the session", settled)
}

// rename asks for the title unless it is given.
func (b *sessionBrowser) rename(session conversation.Card, title string) {
	if title = strings.TrimSpace(title); title == "" {
		b.openSessionRename(session)
		return
	}
	b.renameFromCenter(session, title, nil)
}

func (b *sessionBrowser) openSessionRename(session conversation.Card) {
	title, field := control.LineField("Title", base.EditorConfig{Initial: session.Title, Clipboard: b.clipboard}, control.Required)
	title.SelectAll()
	var dialog *control.Dialog
	leave := func() {
		if b.renameDialog == dialog {
			dialog.Dismiss()
			b.renameDialog = nil
		}
	}
	settled := func(err error) {
		const action = "rename the session"
		switch {
		case b.renameDialog != dialog:
			if err != nil {
				warnFailed(b, action, err)
			}
			return
		case err == nil:
			b.renameDialog = nil
			return
		case errors.Is(err, conversation.ErrRevisionConflict):
			err = fmt.Errorf("%w, open the list again to edit the current title", err)
		}
		dialog.Show()
		warnFailed(dialog, action, err)
	}
	submit := func(base.SubmissionID) (scene.ActionState, error) {
		trimmed := strings.TrimSpace(title.Text())
		switch {
		case b.renameDialog != dialog:
			return scene.Unchanged, nil
		case trimmed == strings.TrimSpace(session.Title):
			leave()
			return scene.Unchanged, nil
		case b.renameFromCenter(session, trimmed, settled):
			dialog.Dismiss()
		default:
			dialog.Warn(sessionTitleOperation.busy().Error())
		}
		return scene.Applied, nil
	}
	dialog = b.stack.Form(control.FormConfig{
		Title: "Rename session", Fields: []*base.Field{field}, Verb: func() string { return "rename" }, Submit: submit,
		Leave: "cancel", CloseRequest: leave,
	})
	b.renameDialog = dialog
	dialog.Show()
}

func (b *sessionBrowser) openSessionDelete(session conversation.Card) {
	if session.ID == b.session.Info.ID {
		b.Warn("open another session before you delete this one")
		return
	}
	if b.deliveries[session.ID] != nil {
		b.Warn("wait for the replies on their way before you delete this session")
		return
	}
	b.confirm.ask("Delete this session permanently?", "Delete", b.pane.title(session), func() { b.deleteSessionFromCenter(session) })
}

func (b *sessionBrowser) updateSessionFromCenter[T any](slot operationSlot, write func(context.Context) (T, error), action string, settled func(error)) bool {
	started := b.tasks.application(slot, write,
		func(_ T, err error) {
			if err != nil {
				if settled != nil {
					settled(err)
				} else {
					warnFailed(b, action, err)
				}
				return
			}
			b.refreshOpenCatalog()
			if settled != nil {
				settled(nil)
			}
		},
	)
	if !started {
		b.Warn(slot.busy().Error())
	}
	return started
}

func (b *sessionBrowser) deleteSessionFromCenter(reviewed conversation.Card) {
	id := reviewed.ID
	slot := sessionDeletionOperation.forTarget(id)
	started := b.tasks.application(slot,
		func(ctx context.Context) (struct{}, error) {
			return struct{}{}, b.runtime.DeleteSession(ctx, reviewed.Deletion())
		},
		func(_ struct{}, err error) {
			if err != nil {
				warnFailed(b, "delete the session", err)
				return
			}
			delete(b.agentDrafts, agentTarget{sessionID: id})
			delete(b.promptDrafts, id)
			b.forgetAway(id)
			b.refreshOpenCatalog()
			if err := b.workbench.ForgetSession(id); err != nil {
				b.Warn("the session is deleted, but its local drafts are not: " + err.Error())
			}
		},
	)
	if !started {
		b.Warn(slot.busy().Error())
	}
}

func compactRelativeAge(at time.Time) string {
	if at.IsZero() {
		return "never"
	}
	amount, unit, recent := format.Elapsed(time.Since(at))
	if recent {
		return "now"
	}
	return strconv.Itoa(amount) + unit
}

// modal is a dialog of any look.
type modal interface {
	Show() bool
	Open() bool
	Foreground() bool
	Dismiss() bool
}

package terminal

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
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
	renameDialog          *dialogFrame
	openings              *pickerDialog[workbench.PendingRun]
	worktrees             *pickerDialog[worktreeChoice]
	pendingWorktree       *worktreeCreation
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
	replayPolicy mutation.ReplayPolicy
	session      *sessionState
	tasks        taskRunner
	stack        *workspaceScene
	confirm      *confirmPrompt
	theme        kit.Theme
	clipboard    program.Clipboard
	presentation func() blockPresentation

	notices      notices
	adoptCurrent func(conversation.Session)
	switchTo     func(string)
	// awaited gets the away sessions that have come to wait since the last read.
	awaited func([]conversation.Session)
}

func (b *sessionBrowser) showCatalog(dashboard *agentDashboard) {
	if b.dialog != nil && b.dialog.Open() || b.tasks.operations.Active(sessionCatalogOperation) {
		return
	}
	pane := &sessionCenterPane{
		theme: b.theme, keys: sessionKeys(), currentID: b.session.current.ID, dashboard: dashboard,
		queue: b.workbench.Queue(), queueRests: b.queueRests, unsent: b.unsent,
		untouched: b.untouched, rowsChanged: b.refreshPreview, dismiss: b.dismissCatalog,
		loadMore: b.loadMoreSessions, toggleFavorite: b.toggleSessionFavorite, rename: b.openSessionRename, delete: b.openSessionDelete,
	}
	b.pane = pane
	rows := pane.rows(func(session conversation.Session) {
		b.dismissCatalog()
		b.switchTo(session.ID)
	})
	if dashboard != nil {
		pane.picker = newPicker(b.theme, rows)
		b.dialog = b.stack.page(base.DialogConfig{Title: dashboardTitle, Content: pane.page(), Dismissed: b.stopCatalogReads})
	} else {
		rows.preview, rows.previewRows = pane.caption, sessionPreviewRows
		sessions := newPickerDialog(pickerDialogConfig[conversation.Session]{
			pickerConfig: rows, stack: b.stack, title: "Sessions", verb: always[conversation.Session]("open"),
			hints: pane.hints, keys: pane.keys, do: pane.act, dismissed: b.stopCatalogReads,
		})
		pane.picker, pane.sheet, b.dialog = sessions.picker, sessions.dialog, sessions.dialog
	}
	pane.watch()
	b.loadSessionCatalog(openSessionCatalog)
}

// untouched sessions were opened and left without a word, like most that a
// terminal starts with. Without a current session, one of them can be its
// replacement.
func (b *sessionBrowser) untouched(session conversation.Session) bool {
	if b.session.freshness == sessionMissing || session.LastRootID != "" || session.Title != "" || session.Favorite || session.Status != protocol.SessionStatusIdle ||
		session.ID == b.session.current.ID || b.deliveries[session.ID] != nil {
		return false
	}
	_, drafted := b.workbench.Draft(session.ID)
	return !drafted && b.workbench.Queue().WaitingCount(session.ID) == 0
}

// unsent is the draft that waits in a session. That of the current one is on
// the page.
func (b *sessionBrowser) unsent(id string) authoring.Message {
	if id == b.session.current.ID {
		return authoring.Message{}
	}
	draft, _ := b.workbench.Draft(id)
	return draft.Message
}

func (b *sessionBrowser) dismiss() {
	b.closeAgentReview()
	if b.worktrees != nil {
		b.worktrees.dialog.Dismiss()
		b.worktrees = nil
	}
	if b.openings != nil {
		b.openings.dialog.Dismiss()
		b.openings = nil
	}
	b.dismissCatalog()
	if b.renameDialog != nil {
		b.renameDialog.Dismiss()
		b.renameDialog = nil
	}
}

func (b *sessionBrowser) tell(message string) { b.place().tell(message) }

func (b *sessionBrowser) warn(message string) { b.place().warn(message) }

func (b *sessionBrowser) place() notices {
	if b.dialog != nil && b.dialog.Open() {
		return b.pane
	}
	return b.notices
}

func (b *sessionBrowser) toggleSessionFavorite(session conversation.Session) {
	b.updateSessionFromCenter(sessionFavoriteOperation.forTarget(session.ID), func(ctx context.Context) (conversation.Session, error) {
		current, err := b.runtime.GetSession(ctx, session.ID)
		if err != nil {
			return conversation.Session{}, err
		}
		if current.Session.Favorite != session.Favorite {
			return current.Session, nil
		}
		return b.runtime.SetFavorite(ctx, session.ID, current.Session.PreferencesVersion, !session.Favorite)
	}, "change the favorite", nil)
}

func (b *sessionBrowser) renameFromCenter(session conversation.Session, title string, settled func(error)) bool {
	return b.updateSessionFromCenter(sessionTitleOperation.forTarget(session.ID), func(ctx context.Context) (conversation.Session, error) {
		return b.runtime.UpdateSession(ctx, conversation.UpdateSession{
			SessionID: session.ID, Title: &title, Version: session.Version,
		})
	}, "rename the session", settled)
}

// rename asks for the title unless it is given.
func (b *sessionBrowser) rename(session conversation.Session, title string) {
	if title = strings.TrimSpace(title); title == "" {
		b.openSessionRename(session)
		return
	}
	b.renameFromCenter(session, title, nil)
}

func (b *sessionBrowser) openSessionRename(session conversation.Session) {
	title, field := lineField("Title", base.EditorConfig{Initial: session.Title, Clipboard: b.clipboard}, requiredText)
	title.SelectAll()
	var dialog *dialogFrame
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
			dialog.warn(sessionTitleOperation.busy().Error())
		}
		return scene.Applied, nil
	}
	dialog = b.stack.form(formDialogConfig{
		title: "Rename session", submit: func() string { return "rename" }, leave: "cancel", closeRequest: leave,
		FormConfig: base.FormConfig{Fields: []*base.Field{field}, Submit: submit},
	})
	b.renameDialog = dialog
	dialog.Show()
}

func (b *sessionBrowser) openSessionDelete(session conversation.Session) {
	if session.ID == b.session.current.ID {
		b.warn("open another session before you delete this one")
		return
	}
	if b.deliveries[session.ID] != nil {
		b.warn("wait for the replies on their way before you delete this session")
		return
	}
	b.confirm.ask("Delete this session permanently?", "Delete", b.pane.title(session), func() { b.deleteSessionFromCenter(session) })
}

func (b *sessionBrowser) updateSessionFromCenter(slot operationSlot, write func(context.Context) (conversation.Session, error), action string, settled func(error)) bool {
	started := b.tasks.application(slot, write,
		func(updated conversation.Session, err error) {
			if err != nil {
				if settled != nil {
					settled(err)
				} else {
					warnFailed(b, action, err)
				}
				return
			}
			if updated.ID == b.session.current.ID {
				b.adoptCurrent(updated)
			}
			b.refreshOpenCatalog()
			if settled != nil {
				settled(nil)
			}
		},
	)
	if !started {
		b.warn(slot.busy().Error())
	}
	return started
}

func (b *sessionBrowser) deleteSessionFromCenter(reviewed conversation.Session) {
	id := reviewed.ID
	slot := sessionDeletionOperation.forTarget(id)
	started := b.tasks.application(slot,
		func(ctx context.Context) (session.ConfirmedDeletion, error) {
			return session.Delete(
				ctx, b.runtime, b.workbench, reviewed, b.replayPolicy,
			)
		},
		func(result session.ConfirmedDeletion, err error) {
			if err != nil {
				warnFailed(b, "delete the session", err)
				return
			}
			delete(b.agentDrafts, agentTarget{sessionID: id})
			delete(b.promptDrafts, id)
			delete(b.away, id)
			b.refreshOpenCatalog()
			if result.LocalCleanupError != nil {
				b.warn("the session is deleted, but its local drafts are not: " + result.LocalCleanupError.Error())
			}
		},
	)
	if !started {
		b.warn(slot.busy().Error())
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

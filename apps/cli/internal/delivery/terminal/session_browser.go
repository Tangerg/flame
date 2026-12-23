package terminal

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	renameSessionDialogHeight = 11
	deleteSessionDialogHeight = 8
)

type sessionBrowser struct {
	pane                  *sessionCenterPane
	dialog                *base.Dialog
	renameDialog          *base.Dialog
	deleteDialog          *base.Dialog
	openings              *pickerDialog[workbench.PendingRun]
	worktrees             *pickerDialog[worktreeChoice]
	pendingWorktree       *worktreeCreation
	review                *interruptPrompts
	catalogIntent         sessionCatalogIntent
	catalogRefreshPending bool
	deliveries            map[string]*agentDelivery
	promptDrafts          map[string]promptDraft
	agentDrafts           map[agentTarget]base.EditorSnapshot
	agentEdits            *base.EditSession

	runtime      Runtime
	workbench    *workbench.Store
	replayPolicy mutation.ReplayPolicy
	session      *sessionState
	tasks        taskRunner
	stack        *workspaceScene
	theme        kit.Theme
	glyphs       kit.Glyphs
	clipboard    program.Clipboard
	presentation func() blockPresentation

	notify       func(string)
	adoptCurrent func(conversation.Session)
	switchTo     func(string)
}

func (b *sessionBrowser) showCatalog(dashboard *agentDashboard) {
	if b.dialog != nil && b.dialog.Open() || b.tasks.operations.Active(sessionCatalogOperation) {
		return
	}
	where := layout.Placement{Width: wideDialogWidth, Height: tallDialogHeight}
	if dashboard != nil {
		where = layout.Placement{}
	}
	b.pane = newSessionCenterPane(b.theme, b.glyphs, dashboard, func(session conversation.Session) {
		b.dismissCatalog()
		b.switchTo(session.ID)
	})
	b.pane.loadMore = b.loadMoreSessions
	b.pane.toggleFavorite = b.toggleSessionFavorite
	b.pane.rename = b.openSessionRename
	b.pane.delete = b.openSessionDelete
	b.pane.picker.Filter().Subscribe(b.refreshPreview)
	b.dialog = b.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:     b.pane.title(),
			Content:   b.pane.Element(),
			Dismissed: b.stopCatalogReads,
		},
		Scope:  b.theme.Scope(),
		Glyphs: b.glyphs,
		Where:  where,
	})
	b.pane.dismiss = b.dismissCatalog
	b.loadSessionCatalog(openSessionCatalog)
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
	if b.deleteDialog != nil {
		b.deleteDialog.Dismiss()
		b.deleteDialog = nil
	}
}

func (b *sessionBrowser) catalogNotice(label string) {
	if b.dialog != nil && b.dialog.Open() {
		b.dialog.SetTitle(b.pane.title() + " · " + statusLineText(label))
		return
	}
	b.notify(label)
}

func (b *sessionBrowser) toggleSessionFavorite(session conversation.Session) {
	b.updateSessionFromCenter(func(ctx context.Context) (conversation.Session, error) {
		current, err := b.runtime.GetSession(ctx, session.ID)
		if err != nil {
			return conversation.Session{}, err
		}
		if current.Session.Favorite != session.Favorite {
			return current.Session, nil
		}
		return b.runtime.SetFavorite(ctx, session.ID, current.Session.PreferencesVersion, !session.Favorite)
	}, "updating favorite", nil)
}

func (b *sessionBrowser) renameFromCenter(session conversation.Session, title string, settled func(error)) bool {
	return b.updateSessionFromCenter(func(ctx context.Context) (conversation.Session, error) {
		return b.runtime.UpdateSession(ctx, conversation.UpdateSession{
			SessionID: session.ID, Title: &title, Version: session.Version,
		})
	}, "renaming session", settled)
}

func (b *sessionBrowser) openSessionRename(session conversation.Session) {
	title := session.Title
	field := base.NewText(base.TextConfig{Label: "Session title", Initial: title, Check: requiredText})
	field.SetClipboard(b.clipboard)
	form := kit.FormConfig{
		Behavior: base.FormConfig{
			Fields: []base.Field{field},
		},
		Scope:  b.theme.Scope(),
		Glyphs: b.glyphs,
		Hints:  []keymap.Action{base.Submit, base.Cancel},
	}
	form.Behavior.Keys = base.DefaultFormKeys()
	var dressed *kit.Form
	var dialog *base.Dialog
	form.Behavior.Submit = func(base.SubmissionID) (scene.ActionState, error) {
		if b.renameDialog != dialog {
			return scene.Unchanged, nil
		}
		trimmed := strings.TrimSpace(field.Text())
		if trimmed == strings.TrimSpace(session.Title) {
			dialog.Dismiss()
			b.renameDialog = nil
			return scene.Unchanged, nil
		}
		started := b.renameFromCenter(session, trimmed, func(err error) {
			if b.renameDialog != dialog {
				return
			}
			if err != nil {
				dressed.Controller().SetTitle("Rename failed: " + err.Error())
				if errors.Is(err, conversation.ErrRevisionConflict) {
					dressed.Controller().SetTitle(dressed.Controller().Title() + "\nClose this edit and reopen Sessions to load the current title.")
				}
				dialog.Show()
				return
			}
			b.renameDialog = nil
		})
		if started {
			dialog.Dismiss()
		} else {
			dressed.Controller().SetTitle("Wait for the current Session action to finish.")
		}
		return scene.Applied, nil
	}
	leave := func() {
		if b.renameDialog == dialog {
			dialog.Dismiss()
			b.renameDialog = nil
		}
	}
	dressed = kit.NewForm(form)
	dialog = b.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   "Rename session",
			Content: dressed.Element(), CloseRequest: leave,
		},
		Scope:  b.theme.Scope(),
		Glyphs: b.glyphs,
		Where:  layout.Placement{Width: compactDialogWidth, Height: renameSessionDialogHeight},
	})
	b.renameDialog = dialog
	dialog.Show()
}

func (b *sessionBrowser) openSessionDelete(session conversation.Session) {
	if session.ID == b.session.current.ID {
		b.catalogNotice("switch away before deleting the current session")
		return
	}
	if b.deliveries[session.ID] != nil {
		b.catalogNotice("wait for pending replies before deleting this session")
		return
	}
	confirmed := false
	choice := base.NewSelect(base.SelectConfig[bool]{Same: base.Equal[bool], Label: "Delete " + displayTitle(session) + "?", Initial: confirmed, Rows: 2, Options: []base.Option[bool]{{Label: cancelLabel, Value: false}, {Label: "Delete permanently", Value: true}}})
	form := kit.FormConfig{
		Behavior: base.FormConfig{
			Fields: []base.Field{choice},
		},
		Scope:  b.theme.Scope(),
		Glyphs: b.glyphs,
		Hints:  []keymap.Action{base.Submit, base.Cancel},
	}
	form.Behavior.Keys = base.DefaultFormKeys()
	var dialog *base.Dialog
	form.Behavior.Submit = func(base.SubmissionID) (scene.ActionState, error) {
		if b.deleteDialog != dialog {
			return scene.Unchanged, nil
		}
		dialog.Dismiss()
		b.deleteDialog = nil
		if selected, ok := choice.Chosen(); ok && selected.Value {
			b.deleteSessionFromCenter(session)
		}
		return scene.Applied, nil
	}
	leave := func() {
		if b.deleteDialog == dialog {
			dialog.Dismiss()
			b.deleteDialog = nil
		}
	}
	dressed := kit.NewForm(form)
	dialog = b.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   "Delete session",
			Content: dressed.Element(), CloseRequest: leave,
		},
		Scope:  b.theme.Scope(),
		Glyphs: b.glyphs,
		Where:  layout.Placement{Width: compactDialogWidth, Height: deleteSessionDialogHeight},
	})
	b.deleteDialog = dialog
	dialog.Show()
}

func (b *sessionBrowser) updateSessionFromCenter(write func(context.Context) (conversation.Session, error), label string, settled func(error)) bool {
	started := b.tasks.application(sessionCenterOperation,
		write,
		func(updated conversation.Session, err error) {
			if err != nil {
				if settled != nil {
					settled(err)
				}
				b.catalogNotice(label + " failed: " + err.Error())
				return
			}
			if updated.ID == b.session.current.ID {
				b.adoptCurrent(updated)
			}
			b.refreshOpenCatalog()
			b.catalogNotice(label + " complete")
			if settled != nil {
				settled(nil)
			}
		},
	)
	if !started {
		b.catalogNotice(sessionCenterOperation.busy().Error())
	}
	return started
}

func (b *sessionBrowser) deleteSessionFromCenter(reviewed conversation.Session) {
	id := reviewed.ID
	started := b.tasks.application(sessionCenterOperation,
		func(ctx context.Context) (session.ConfirmedDeletion, error) {
			return session.Delete(
				ctx, b.runtime, b.workbench, reviewed, b.replayPolicy,
			)
		},
		func(result session.ConfirmedDeletion, err error) {
			if err != nil {
				b.catalogNotice(err.Error())
				return
			}
			delete(b.agentDrafts, agentTarget{sessionID: id})
			delete(b.promptDrafts, id)
			b.refreshOpenCatalog()
			if result.LocalCleanupError != nil {
				b.catalogNotice("session deleted. Local state cleanup is pending (" + result.LocalCleanupError.Error() + ")")
				return
			}
			b.catalogNotice("deleted session")
		},
	)
	if !started {
		b.catalogNotice(sessionCenterOperation.busy().Error())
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

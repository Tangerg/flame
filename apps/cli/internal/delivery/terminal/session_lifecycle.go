package terminal

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type sessionRoot interface {
	presentSession(changed bool)
	currentTranscript() *transcriptView
	newTranscript(readingHistory bool) *transcriptView
	presentTranscript(transcript *transcriptView) *transcriptView
	enterSessionHealth()
	dismissModals()
	followRuntimeChanges()
	requireRuntimeFeature(feature string) error
}

type sessionLifecycle struct {
	session      *sessionState
	afterRelease func()
	root         sessionRoot

	runtime        Runtime
	workbench      *workbench.Store
	queue          *workbench.Queue
	localDirectory string
	tasks          taskRunner
	report         func(workbenchConcern, error)

	status   *statusView
	prompt   *promptView
	activity *activityView

	runs             *runs
	composer         *promptComposer
	prompts          *interruptPrompts
	steering         *steerDesk
	reader           *readerSurface
	confirm          *confirmPrompt
	sessions         *sessionBrowser
	workspaceChoices *pickerDialog[workspaceChoice]
}

func (l *sessionLifecycle) NewSession() {
	l.startSessionInWorkspace(l.session.Workspace.Path)
}

// continueHeld releases the session once the user has checked the actions that
// hold it.
func (l *sessionLifecycle) continueHeld(proceed func()) {
	held := l.session.Session()
	admitted := func() bool { return l.session.Session().Held() }
	l.confirm.askWhile(format.ContinueHeld, "Continue", format.Unresolved(held.Current.Unresolved), admitted, func() {
		l.runSessionChange(wording{doing: "continuing the session", do: "continue the session"}, editSession,
			func(ctx context.Context) (struct{}, error) {
				return struct{}{}, l.runtime.AcknowledgeEffects(ctx, held)
			},
			func(struct{}) error {
				l.afterRelease = proceed
				l.finishRelease()
				return nil
			},
		)
	})
}

// Either the receipt or the observed release can arrive first.
func (l *sessionLifecycle) finishRelease() {
	if l.afterRelease == nil || l.session.Session().Held() {
		return
	}
	proceed := l.afterRelease
	l.afterRelease = nil
	proceed()
}

func (l *sessionLifecycle) ForkSession(title string) {
	l.forkSession("", strings.TrimSpace(title))
}

func (l *sessionLifecycle) forkSession(through, title string) {
	source := l.session.Info.Session
	text := wording{doing: "forking the session", done: "forked the session", do: "fork the session"}
	l.runSessionMutation(sessionChangeText{wording: text}, editSession, func(ctx context.Context) (protocol.Session, error) {
		return l.runtime.ForkFromSession(ctx, source, through, title)
	})
}

func (l *sessionLifecycle) switchSession(id string) {
	if id == l.session.Info.ID && !l.session.missing {
		return
	}
	if err := l.sessions.checkAgentTransfer(id); err != nil {
		l.status.warn(err.Error())
		return
	}
	if l.beginSessionChange("open the session", attachSession) {
		l.openSession(id, "opening the session")
	}
}

type sessionInstallation struct {
	snapshot   conversation.View
	transcript *transcriptView
	authoring  workbench.ActivatedSession
}

func (l *sessionLifecycle) prepareSessionInstallation(snapshot conversation.View) (sessionInstallation, error) {
	transcript, err := l.renderTranscript(snapshot, l.session.Info.Key() == snapshot.Info.Key() && l.root.currentTranscript().readingHistory())
	if err != nil {
		return sessionInstallation{}, fmt.Errorf("install session: %w", err)
	}
	activated, err := l.activateSessionAuthoring(snapshot.Session())
	if err != nil {
		transcript.Close()
		return sessionInstallation{}, err
	}
	return sessionInstallation{snapshot: snapshot, transcript: transcript, authoring: activated}, nil
}

func (l *sessionLifecycle) activateSessionAuthoring(session conversation.Session) (workbench.ActivatedSession, error) {
	current, err := l.composer.unsentDraft()
	if err != nil {
		return workbench.ActivatedSession{}, err
	}
	if err := l.composer.saveDraft(current); err != nil {
		return workbench.ActivatedSession{}, fmt.Errorf("save source session draft: %w", err)
	}
	activation := workbench.SessionActivation{SessionID: session.ID, WorkspacePath: session.Workspace.Path}
	if session.ID != l.session.Info.ID {
		if l.session.missing {
			activation = activation.ReplacingDeletedSession(l.session.Info.ID)
		} else if change := l.session.change; change != nil {
			activation = activation.TransferringDraftFrom(l.session.Info.ID, change.baseline)
		}
	}
	activated, err := l.workbench.ActivateSession(activation)
	if err != nil {
		return workbench.ActivatedSession{}, fmt.Errorf("activate session authoring state: %w", err)
	}
	return activated, nil
}

func (l *sessionLifecycle) install(s sessionInstallation) {
	delivery := l.sessions.deliveries[s.snapshot.Info.ID]
	if delivery != nil {
		l.tasks.operations.Cancel(delivery.slot)
		delete(l.sessions.deliveries, s.snapshot.Info.ID)
	}
	previous := *l.session
	previousSessionID := previous.Info.ID
	opened := previous.Info.Key() != s.snapshot.Info.Key()
	if previousSessionID != "" && previousSessionID != s.snapshot.Info.ID && !l.session.missing {
		// An empty editor can still undo a deletion or redo an insertion.
		l.sessions.promptDrafts[previousSessionID] = l.prompt.currentDraft()
		l.sessions.leave(previousSessionID)
		queued := previous.busy() && l.queue.WaitingCount(previousSessionID) != 0 || l.runs.nextPromptDue()
		if queued || l.workbench.HasSteers(previousSessionID) {
			l.sessions.goOnBehind(previousSessionID, l.runs.execution.queue)
		}
	}
	l.sessions.forgetAway(s.snapshot.Info.ID)
	l.session.missing = false
	l.afterRelease = nil
	l.prepareReplacement(s.snapshot, s.transcript)
	l.tasks.operations.CancelSession()
	l.adopt(s.snapshot)
	l.queue.ReleasePreparation(previousSessionID)
	l.runs.execution.opening = nil
	switch {
	case delivery != nil:
		l.runs.execution.queue = delivery.queue
	case opened:
		l.runs.restQueue()
	}
	previousTranscript := l.root.presentTranscript(s.transcript)
	// Refreshing the same session saved this editor's draft immediately before
	// activation. Replaying it would reset the caret, undo stack and history.
	if previousSessionID != s.snapshot.Info.ID || previous.missing || previous.Workspace != s.snapshot.Workspace || s.authoring.Rollback != nil {
		l.installSessionDraft(s.authoring)
	}
	l.root.enterSessionHealth()
	previousTranscript.Close()
	l.restoreActivity(&previous)
	l.runs.syncAnimation()
	l.steering.follow()
	l.restoreSessionOutbox()
	if l.session.Workspace != previous.Workspace {
		l.root.followRuntimeChanges()
	}
}

func (l *sessionLifecycle) installSessionDraft(activated workbench.ActivatedSession) {
	id := l.session.Info.ID
	draft, parked := l.sessions.promptDrafts[id]
	delete(l.sessions.promptDrafts, id)
	l.composer.recall = nil
	// Only a detached editor for this exact draft can carry its undo history.
	if parked && activated.Rollback == nil {
		saved, err := editorDraft(draft.editor.Controller())
		if err != nil {
			warnFailed(l.status, "restore the edits of the draft", err)
		} else if saved.Equal(activated.Draft) {
			l.prompt.showEditor(draft)
			return
		}
	}
	editor := l.prompt.newEditor()
	installDraft(editor.Controller(), activated.Draft)
	l.prompt.showEditor(promptDraft{editor: editor})
}

func (l *sessionLifecycle) installSnapshot(snapshot conversation.View) error {
	if snapshot.Info.ID != l.session.Info.ID {
		if err := l.runs.detachBlocker(); err != nil {
			return err
		}
		if err := l.sessions.checkAgentTransfer(snapshot.Info.ID); err != nil {
			return err
		}
	}
	installation, err := l.prepareSessionInstallation(snapshot)
	if err != nil {
		return err
	}
	l.install(installation)
	if l.session.change != nil && !l.session.busy() {
		l.status.tell(l.session.change.acknowledgement())
	}
	var notices []string
	if recovery := installation.authoring.Rollback; recovery != nil {
		notices = append(notices, rollbackRecoveryNotice(*recovery))
	}
	if discarded := installation.authoring.DiscardedPrompts; discarded != 0 {
		notices = append(notices, fmt.Sprintf("discarded %s from the deleted session", countedNoun(discarded, "queued prompt")))
	}
	if len(notices) != 0 {
		l.status.tell(strings.Join(notices, format.Separator))
	}
	return nil
}

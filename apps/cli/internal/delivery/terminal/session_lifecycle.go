package terminal

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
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
	state sessionState
	root  sessionRoot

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
	l.startSessionInWorkspace(l.state.Workspace.Path)
}

// continueHeld releases the session once the user has checked the actions that
// hold it.
func (l *sessionLifecycle) continueHeld(proceed func()) {
	held := l.state.Session()
	admitted := func() bool { return l.state.Session().Held() }
	l.confirm.askWhile(format.ContinueHeld, "Continue", format.Unresolved(held.Current.Unresolved), admitted, func() {
		l.runSessionChange(wording{doing: "continuing the session", do: "continue the session"}, editSession,
			func(ctx context.Context) (conversation.View, error) {
				return l.runtime.AcknowledgeEffects(ctx, held)
			},
			func(updated conversation.View) error {
				if err := l.installRefreshedSnapshot(updated); err != nil {
					return err
				}
				proceed()
				return nil
			},
		)
	})
}

func (l *sessionLifecycle) ForkSession(title string) {
	l.forkSession(conversation.ForkSession{SessionID: l.state.Info.ID, Title: strings.TrimSpace(title)})
}

func (l *sessionLifecycle) forkSessionFromRun(runID, label string) {
	l.forkSession(conversation.ForkSession{
		SessionID: l.state.Info.ID, FromRunID: runID, Title: "Fork from " + label,
	})
}

func (l *sessionLifecycle) forkSession(request conversation.ForkSession) {
	text := wording{doing: "forking the session", done: "forked the session", do: "fork the session"}
	l.runSessionMutation(sessionChangeText{wording: text}, readCommittedSession, func(ctx context.Context) (conversation.Session, error) {
		return l.runtime.ForkSession(ctx, request)
	})
}

func (l *sessionLifecycle) switchSession(id string) {
	if id == l.state.Info.ID && l.state.freshness != sessionMissing {
		return
	}
	if err := l.sessions.checkAgentTransfer(id); err != nil {
		l.status.warn(err.Error())
		return
	}
	l.runSessionChange(wording{doing: "opening the session", do: "open the session"}, attachSession,
		func(ctx context.Context) (openedSession, error) {
			return openTerminalSession(ctx, l.runtime, l.workbench, id, "")
		},
		func(opened openedSession) error {
			if err := l.installSnapshot(opened.snapshot); err != nil {
				return err
			}
			if len(opened.unconfirmed) > 0 {
				l.status.warn(strings.Join(opened.unconfirmed, format.Separator))
			}
			return nil
		},
	)
}

type sessionInstallation struct {
	snapshot   conversation.View
	transcript *transcriptView
	authoring  workbench.ActivatedSession
}

func (l *sessionLifecycle) prepareSessionInstallation(snapshot conversation.View) (sessionInstallation, error) {
	transcript, err := l.renderTranscript(snapshot, false)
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
	if session.ID != l.state.Info.ID {
		if l.state.freshness == sessionMissing {
			activation = activation.ReplacingDeletedSession(l.state.Info.ID)
		} else if change := l.state.change; change != nil {
			activation = activation.TransferringDraftFrom(l.state.Info.ID, change.baseline)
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
	previous := l.state
	previousSessionID := previous.Info.ID
	opened := previous.Info.Key() != s.snapshot.Info.Key()
	if previousSessionID != "" && previousSessionID != s.snapshot.Info.ID && l.state.freshness != sessionMissing {
		// An empty editor can still undo a deletion or redo an insertion.
		l.sessions.promptDrafts[previousSessionID] = l.prompt.currentDraft()
		l.sessions.leave(previousSessionID)
		if previous.busy() {
			l.sessions.goOnBehind(previousSessionID, l.runs.execution.queue)
		}
	}
	delete(l.sessions.away, s.snapshot.Info.ID)
	if previousSessionID != s.snapshot.Info.ID || l.state.freshness == sessionMissing {
		l.state.freshness = sessionObserved
	}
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
	if previousSessionID != s.snapshot.Info.ID || previous.freshness == sessionMissing || previous.Workspace != s.snapshot.Workspace || s.authoring.Rollback != nil {
		l.installSessionDraft(s.authoring)
	}
	l.root.enterSessionHealth()
	previousTranscript.Close()
	l.restoreActivity(&previous)
	l.runs.syncAnimation()
	l.steering.follow(s.snapshot)
	l.runs.restoreSessionOutbox()
	if l.state.Workspace != previous.Workspace {
		l.root.followRuntimeChanges()
	}
	if !l.state.busy() && l.state.freshness == sessionStale {
		l.refreshInvalidatedSession(refreshAfterChange)
	}
}

func (l *sessionLifecycle) installSessionDraft(activated workbench.ActivatedSession) {
	id := l.state.Info.ID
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
	if snapshot.Info.ID != l.state.Info.ID {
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
	if l.state.change != nil && !l.state.busy() {
		l.status.tell(l.state.change.acknowledgement())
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

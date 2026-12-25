package terminal

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/attachment"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type sessionRoot interface {
	presentSession(session conversation.Session, changed bool)
	currentTranscript() *transcriptView
	newTranscript() *transcriptView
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
	replayPolicy   mutation.ReplayPolicy
	localDirectory string
	tasks          taskRunner
	report         func(workbenchConcern, error)

	status   *statusView
	prompt   *promptView
	header   *sessionHeader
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
	l.startSessionInWorkspace(l.state.current.Workspace.Path)
}

// continueHeld releases the session once the user has checked the actions that
// hold it.
func (l *sessionLifecycle) continueHeld(proceed func()) {
	held := l.state.current
	admitted := func() bool { return l.state.current.Held() }
	l.confirm.askWhile(format.ContinueHeld, "Continue", format.Unresolved(held.Unresolved), admitted, func() {
		l.runSessionChange(wording{doing: "continuing the session", do: "continue the session"}, editSession,
			func(ctx context.Context) (conversation.Session, error) {
				return l.runtime.AcknowledgeEffects(ctx, held)
			},
			func(updated conversation.Session) error {
				l.setActiveSession(updated)
				proceed()
				return nil
			},
		)
	})
}

func (l *sessionLifecycle) ForkSession(title string) {
	l.forkSession(conversation.ForkSession{SessionID: l.state.current.ID, Title: strings.TrimSpace(title)})
}

func (l *sessionLifecycle) forkSessionFromRun(runID, label string) {
	l.forkSession(conversation.ForkSession{
		SessionID: l.state.current.ID, FromRunID: runID, Title: "Fork from " + label,
	})
}

func (l *sessionLifecycle) forkSession(request conversation.ForkSession) {
	text := wording{doing: "forking the session", done: "forked the session", do: "fork the session"}
	l.runSessionMutation(sessionChangeText{wording: text}, readCommittedSession, func(ctx context.Context) (sessionMutationResult, error) {
		forked, err := session.Fork(ctx, l.runtime, l.workbench, request, l.replayPolicy)
		return sessionMutationResult{session: forked.Session, cleanupErr: forked.LocalCleanupError}, err
	})
}

func (l *sessionLifecycle) switchSession(id string) {
	if id == l.state.current.ID && l.state.freshness != sessionMissing {
		return
	}
	if err := l.sessions.checkAgentTransfer(id); err != nil {
		l.status.warn(err.Error())
		return
	}
	l.runSessionChange(wording{doing: "opening the session", do: "open the session"}, attachSession,
		func(ctx context.Context) (openedSession, error) {
			return openTerminalSession(ctx, l.runtime, l.workbench, l.replayPolicy, id, "")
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
	snapshot    conversation.SessionSnapshot
	attachments *attachment.Resolver
	projection  sessionProjection
	authoring   workbench.ActivatedSession
}

func (l *sessionLifecycle) prepareSessionInstallation(snapshot conversation.SessionSnapshot) (sessionInstallation, error) {
	attachments, err := attachment.New(authoringDirectory(l.localDirectory, snapshot.Session.Workspace.Path))
	if err != nil {
		return sessionInstallation{}, fmt.Errorf("session attachments: %w", err)
	}
	projection, err := l.projectSession(snapshot)
	if err != nil {
		return sessionInstallation{}, fmt.Errorf("install session: %w", err)
	}
	activated, err := l.activateSessionAuthoring(snapshot.Session)
	if err != nil {
		projection.close()
		return sessionInstallation{}, err
	}
	return sessionInstallation{
		snapshot: snapshot, attachments: attachments, projection: projection, authoring: activated,
	}, nil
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
	if session.ID != l.state.current.ID {
		if l.state.freshness == sessionMissing {
			activation = activation.ReplacingDeletedSession(l.state.current.ID)
		} else if change := l.state.change; change != nil {
			activation = activation.TransferringDraftFrom(l.state.current.ID, change.baseline)
		}
	}
	activated, err := l.workbench.ActivateSession(activation)
	if err != nil {
		return workbench.ActivatedSession{}, fmt.Errorf("activate session authoring state: %w", err)
	}
	return activated, nil
}

func (l *sessionLifecycle) install(s sessionInstallation) {
	delivery := l.sessions.deliveries[s.snapshot.Session.ID]
	if delivery != nil {
		l.tasks.operations.Cancel(delivery.slot)
		delete(l.sessions.deliveries, s.snapshot.Session.ID)
	}
	previousSessionID := l.state.current.ID
	opened := l.state.current.Key() != s.snapshot.Session.Key()
	previousWorkspace := l.state.current.Workspace
	previous := l.runs.conversation()
	if previousSessionID != "" && previousSessionID != s.snapshot.Session.ID && l.state.freshness != sessionMissing {
		// An empty editor can still undo a deletion or redo an insertion.
		l.sessions.promptDrafts[previousSessionID] = l.prompt.currentDraft()
		l.sessions.leave(previousSessionID)
		if previous.Busy() {
			l.sessions.goOnBehind(previousSessionID, l.runs.execution.queue)
		}
	}
	delete(l.sessions.away, s.snapshot.Session.ID)
	if previousSessionID != s.snapshot.Session.ID || l.state.freshness == sessionMissing {
		l.state.freshness = sessionObserved
		previous = nil
	}
	l.prepareSessionProjectionReplacement(s.snapshot.Session, s.projection)
	l.tasks.operations.CancelSession()
	l.setActiveSession(s.snapshot.Session)
	l.queue.ReleasePreparation(previousSessionID)
	l.runs.switchProjection(s.projection.conversation)
	switch {
	case delivery != nil:
		l.runs.execution.queue = delivery.queue
	case opened:
		l.runs.execution.restQueue()
	}
	l.composer.attachments = s.attachments
	previousTranscript := l.root.presentTranscript(s.projection.transcript)
	// Refreshing the same session saved this editor's draft immediately before
	// activation. Replaying it would reset the caret, undo stack and history.
	if previous == nil || previousWorkspace != s.snapshot.Session.Workspace || s.authoring.Rollback != nil {
		l.installSessionDraft(s.authoring)
	}
	l.root.enterSessionHealth()
	previousTranscript.Close()
	l.restoreActivity(s.snapshot, previous)
	l.runs.syncAnimation()
	l.steering.follow(s.snapshot)
	l.runs.restoreSessionOutbox()
	if l.state.current.Workspace != previousWorkspace {
		l.root.followRuntimeChanges()
	}
	if l.runs.conversation().Phase() == conversation.Idle && l.state.freshness == sessionStale {
		l.refreshInvalidatedSession(refreshAfterChange)
	}
}

func (l *sessionLifecycle) installSessionDraft(activated workbench.ActivatedSession) {
	id := l.state.current.ID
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

func (l *sessionLifecycle) installSnapshot(snapshot conversation.SessionSnapshot) error {
	if snapshot.Session.ID != l.state.current.ID {
		if err := l.runs.detachBlocker(); err != nil {
			return err
		}
		if err := l.sessions.checkAgentTransfer(snapshot.Session.ID); err != nil {
			return err
		}
	}
	installation, err := l.prepareSessionInstallation(snapshot)
	if err != nil {
		return err
	}
	l.install(installation)
	if l.state.change != nil && l.runs.conversation().Phase() == conversation.Idle {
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

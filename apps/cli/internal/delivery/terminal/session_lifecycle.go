package terminal

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/attachment"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type sessionRoot interface {
	message(label string)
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

func (l *sessionLifecycle) RenameSession(title string) {
	if l.runs.observing() {
		l.root.message("finish or cancel the current run before renaming the session")
		return
	}
	title = strings.TrimSpace(title)
	if title == "" {
		l.root.message("/rename needs a non-empty title")
		return
	}
	target := l.state.current
	l.runSessionChange("renaming session", editSession,
		func(ctx context.Context) (conversation.Session, error) {
			return l.runtime.UpdateSession(ctx, conversation.UpdateSession{
				SessionID: target.ID, Title: &title, Version: target.Version,
			})
		},
		func(updated conversation.Session) error {
			l.setActiveSession(updated)
			l.root.message("renamed session to " + updated.Title)
			return nil
		},
	)
}

func (l *sessionLifecycle) ForkSession(title string) {
	l.forkSession(conversation.ForkSession{SessionID: l.state.current.ID, Title: strings.TrimSpace(title)})
}

func (l *sessionLifecycle) forkSessionFromRun(runID string) {
	l.forkSession(conversation.ForkSession{
		SessionID: l.state.current.ID, FromRunID: runID, Title: "Fork from " + shortIdentity(runID),
	})
}

func (l *sessionLifecycle) forkSession(request conversation.ForkSession) {
	text := sessionChangeText{working: "forking session", committed: "forked session"}
	if request.FromRunID != "" {
		text.working += " from " + shortIdentity(request.FromRunID)
	}
	l.runSessionMutation(text, readCommittedSession, func(ctx context.Context) (sessionMutationResult, error) {
		forked, err := session.Fork(ctx, l.runtime, l.workbench, request, l.replayPolicy)
		return sessionMutationResult{session: forked.Session, cleanupErr: forked.LocalCleanupError}, err
	})
}

func (l *sessionLifecycle) switchSession(id string) {
	if id == l.state.current.ID && l.state.freshness != sessionMissing {
		l.root.message("already in " + displayTitle(l.state.current))
		return
	}
	l.runSessionChange("loading session", attachSession,
		func(ctx context.Context) (openedSession, error) {
			return openTerminalSession(ctx, l.runtime, l.workbench, l.replayPolicy, id, "")
		},
		func(opened openedSession) error {
			if result := opened.steer; result.Outcome() == mutation.Confirmed {
				l.steering.receipts.confirm(result)
			}
			if err := l.installSnapshot(opened.snapshot); err != nil {
				return err
			}
			l.report(workbenchSteerOutbox, opened.steerIssue)
			for _, notice := range opened.recoveryNotices() {
				l.root.message(notice)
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
		} else if change := l.state.change; change != nil && change.created && l.state.current.Sealed() {
			activation = activation.LeavingSealedSession(l.state.current.ID)
		} else if change != nil {
			activation = activation.TransferringDraftFrom(l.state.current.ID, change.baseline)
		}
	}
	activated, err := l.workbench.ActivateSession(activation)
	if err != nil {
		return workbench.ActivatedSession{}, fmt.Errorf("activate session authoring state: %w", err)
	}
	return activated, nil
}

func readSessionAfterMutation(ctx context.Context, sessionID string, read func(context.Context, string) (conversation.SessionSnapshot, error)) (conversation.SessionSnapshot, error) {
	for failures := 0; ; {
		snapshot, err := read(ctx, sessionID)
		if err == nil {
			return snapshot, nil
		}
		failures++
		delay, shouldRetry, policyErr := retry.ReconnectDelay(failures, err)
		if policyErr != nil {
			return conversation.SessionSnapshot{}, policyErr
		}
		if !shouldRetry {
			return conversation.SessionSnapshot{}, err
		}
		if err := retry.Wait(ctx, delay); err != nil {
			return conversation.SessionSnapshot{}, err
		}
	}
}

func (l *sessionLifecycle) install(s sessionInstallation) {
	if delivery := l.sessions.deliveries[s.snapshot.Session.ID]; delivery != nil {
		l.tasks.operations.Cancel(delivery.slot)
		delete(l.sessions.deliveries, s.snapshot.Session.ID)
	}
	previousSessionID := l.state.current.ID
	previousWorkspace := l.state.current.Workspace
	previous := l.runs.conversation()
	if previousSessionID != "" && previousSessionID != s.snapshot.Session.ID && l.state.freshness != sessionMissing {
		// An empty editor can still undo a deletion or redo an insertion.
		l.sessions.promptDrafts[previousSessionID] = l.prompt.currentDraft()
	}
	if previousSessionID != s.snapshot.Session.ID || l.state.freshness == sessionMissing {
		l.state.freshness = sessionObserved
		previous = nil
	}
	l.prepareSessionProjectionReplacement(s.snapshot.Session, s.projection)
	l.tasks.operations.CancelSession()
	l.setActiveSession(s.snapshot.Session)
	l.queue.ReleasePreparation(previousSessionID)
	l.runs.switchProjection(s.projection.conversation)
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
	l.runs.restoreSessionOutbox()
	if l.state.current.Workspace != previousWorkspace {
		l.root.followRuntimeChanges()
	}
	if l.runs.conversation().Phase() == conversation.Idle && l.state.freshness == sessionStale {
		l.refreshInvalidatedSession(refreshAfterChange)
	}
	l.steering.restoreSteerReceipts(s.snapshot)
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
			l.root.message("read suspended draft: " + err.Error())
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
		l.root.message("session · " + displayTitle(snapshot.Session))
	}
	var notices []string
	if recovery := installation.authoring.Rollback; recovery != nil {
		notices = append(notices, rollbackRecoveryNotice(*recovery))
	}
	if discarded := installation.authoring.DiscardedPrompts; discarded != 0 {
		notices = append(notices, fmt.Sprintf("discarded %s from the deleted session", countedNoun(discarded, "queued prompt")))
	}
	if len(notices) != 0 {
		l.root.message(strings.Join(notices, " · "))
	}
	return nil
}

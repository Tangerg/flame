package terminal

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

var errSessionRequiredForPrompt = errors.New("open a session before sending a prompt")

type sessionChange struct {
	baseline workbench.Draft
	receipt  *sessionChangeReceipt
	created  bool
}

func (c *sessionChange) acknowledgement() string {
	if c.receipt == nil || c.receipt.evident {
		return ""
	}
	return c.receipt.summary()
}

type sessionChangeText struct {
	working   string
	committed string
	// The opened page shows an evident change without an acknowledgement.
	evident bool
}

type sessionChangeReceipt struct {
	session conversation.Session
	action  string
	evident bool
}

type sessionMutationResult struct {
	session    conversation.Session
	cleanupErr error
}

func (r sessionChangeReceipt) summary() string {
	return r.action + " · " + displayTitle(r.session)
}

type sessionOpeningSource uint8

const (
	readCommittedSession sessionOpeningSource = iota
	openCreatedSession
)

type sessionChangeKind uint8

const (
	editSession sessionChangeKind = iota
	attachSession
)

func (l *sessionLifecycle) runSessionMutation(text sessionChangeText, source sessionOpeningSource, command func(context.Context) (sessionMutationResult, error)) {
	kind := editSession
	if source == openCreatedSession {
		kind = attachSession
	}
	if !l.beginSessionChange(text.working, kind) {
		return
	}
	l.runSessionChangeStep(text.working, command, func(committed sessionMutationResult, err error) {
		if err != nil {
			l.root.message(text.working + " failed: " + err.Error())
			l.settleSessionChange(err)
			return
		}
		receipt := &sessionChangeReceipt{session: committed.session, action: text.committed, evident: text.evident}
		l.state.change.receipt = receipt
		if source == openCreatedSession {
			l.state.change.created = true
			l.finishSessionOpening(conversation.SessionSnapshot{Session: receipt.session}, nil)
			return
		}
		l.runSessionChangeStep(receipt.summary()+" · opening",
			func(ctx context.Context) (conversation.SessionSnapshot, error) {
				return readSessionAfterMutation(ctx, receipt.session.ID, l.runtime.GetSession)
			},
			func(snapshot conversation.SessionSnapshot, err error) {
				l.finishSessionOpening(snapshot, err)
				l.report(workbenchSessionFork, committed.cleanupErr)
			},
		)
	})
}

func (l *sessionLifecycle) finishSessionOpening(snapshot conversation.SessionSnapshot, err error) {
	if err == nil {
		err = l.installSnapshot(snapshot)
	}
	if err != nil {
		l.abandonSessionOpening("could not open: " + err.Error())
	}
	l.settleSessionChange(err)
}

func (l *sessionLifecycle) runSessionChange[T any](label string, kind sessionChangeKind, work func(context.Context) (T, error), apply func(T) error) {
	if !l.beginSessionChange(label, kind) {
		return
	}
	l.runSessionChangeStep(label, work, func(result T, err error) {
		if err == nil {
			err = apply(result)
		}
		if err != nil {
			l.root.message(label + " failed: " + err.Error())
		}
		l.settleSessionChange(err)
	})
}

func (l *sessionLifecycle) beginSessionChange(label string, kind sessionChangeKind) bool {
	if kind == editSession && l.runs.observing() {
		l.root.message("finish or cancel the current run before changing sessions")
		return false
	}
	if err := l.runs.detachBlocker(); err != nil {
		l.root.message(err.Error())
		return false
	}
	if l.tasks.operations.Active(sessionChangeOperation) {
		l.root.message(sessionChangeOperation.busy().Error())
		return false
	}
	if l.tasks.operations.Active(sessionCenterOperation) {
		l.root.message(sessionCenterOperation.busy().Error())
		return false
	}
	l.tasks.operations.Cancel(runtimeStatusOperation)
	l.sessions.dismissCatalog()
	baseline, err := l.composer.unsentDraft()
	if err != nil {
		l.root.message(label + " failed: " + err.Error())
		return false
	}
	if err := l.composer.saveDraft(baseline); err != nil {
		l.report(workbenchDraft, fmt.Errorf("draft not saved · retry the session change · %w", err))
		return false
	}
	l.report(workbenchDraft, nil)
	l.supersedeSessionRefresh()
	l.state.change = &sessionChange{baseline: baseline}
	return true
}

// Only the observation can move. Starts, cancellations, decisions and local
// follow-ups still need the current session's authoring and settlement paths.
func (r *runs) detachBlocker() error {
	if r.cancelPending() {
		return errors.New("wait for runtime cancellation to finish")
	}
	if r.tasks.operations.Active(inputPreparationOperation) || r.execution.opening != nil {
		return errors.New("wait for the current input to be accepted")
	}
	if !r.observing() {
		return nil
	}
	phase := r.conversation().Phase()
	// Runtime streams nothing for a waiting Run until it has the decisions.
	deciding := phase == conversation.Waiting && r.following()
	if phase == conversation.Idle || deciding || r.conversation().RunID() == "" ||
		r.tasks.operations.BlocksRunAdmission() || r.tasks.operations.Active(steerRunOperation) {
		return errors.New("wait for the current run action to finish")
	}
	if _, pending := r.queue.Head(r.session.current.ID); pending {
		return errors.New("wait for queued prompts or remove them before switching sessions")
	}
	return nil
}

func (l *sessionLifecycle) runSessionChangeStep[T any](label string, work func(context.Context) (T, error), apply func(T, error)) {
	l.root.message(label)
	if !l.tasks.sessionFence(sessionChangeOperation, work, apply) {
		var zero T
		apply(zero, sessionChangeOperation.busy())
	}
}

func (l *sessionLifecycle) cancelSessionChange() bool {
	if !l.tasks.operations.Cancel(sessionChangeOperation) {
		return false
	}
	if l.state.change.receipt == nil {
		l.root.message("stopped waiting for session change")
	} else {
		l.abandonSessionOpening("opening canceled")
	}
	l.settleSessionChange(nil)
	return true
}

func (l *sessionLifecycle) abandonSessionOpening(reason string) {
	receipt := l.state.change.receipt
	if receipt.session.ID == l.state.current.ID {
		l.state.invalidate()
	}
	l.root.message(receipt.summary() + " · " + reason)
}

func (l *sessionLifecycle) settleSessionChange(err error) {
	l.state.change = nil
	if errors.Is(err, conversation.ErrRevisionConflict) {
		l.state.invalidate()
	}
	if l.state.freshness == sessionStale && l.runs.conversation().Phase() != conversation.Running &&
		!l.runs.following() && !l.runs.cancelPending() {
		l.refreshInvalidatedSession(refreshAfterChange)
	}
}

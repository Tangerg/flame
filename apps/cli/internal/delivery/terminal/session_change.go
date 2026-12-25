package terminal

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

var (
	errSessionRequiredForPrompt = errors.New("open a session before sending a prompt")
	errRunFirst                 = errors.New("finish or stop the current run first")
)

type sessionChange struct {
	baseline workbench.Draft
	receipt  *sessionChangeReceipt
}

func (c *sessionChange) acknowledgement() string {
	if c.receipt == nil || c.receipt.evident {
		return ""
	}
	return c.receipt.summary()
}

type sessionChangeText struct {
	wording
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
	if title := statusLineText(r.session.Title); title != "" {
		return r.action + format.Separator + title
	}
	return r.action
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
	if !l.beginSessionChange(text.do, kind) {
		return
	}
	l.runSessionChangeStep(text.doing, command, func(committed sessionMutationResult, err error) {
		if err != nil {
			warnFailed(l.status, text.do, err)
			l.settleSessionChange(err)
			return
		}
		receipt := &sessionChangeReceipt{session: committed.session, action: text.done, evident: text.evident}
		l.state.change.receipt = receipt
		if source == openCreatedSession {
			l.finishSessionOpening(conversation.SessionSnapshot{Session: receipt.session}, nil)
			return
		}
		l.runSessionChangeStep(receipt.summary()+" · opening",
			l.sessionReader(receipt.session.ID),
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
		l.abandonSessionOpening()
		l.status.warn(l.state.change.receipt.summary() + " · could not open it: " + err.Error())
	}
	l.settleSessionChange(err)
}

func (l *sessionLifecycle) runSessionChange[T any](text wording, kind sessionChangeKind, work func(context.Context) (T, error), apply func(T) error) {
	if !l.beginSessionChange(text.do, kind) {
		return
	}
	l.runSessionChangeStep(text.doing, work, func(result T, err error) {
		if err == nil {
			err = apply(result)
		}
		if err != nil {
			warnFailed(l.status, text.do, err)
		}
		l.settleSessionChange(err)
	})
}

func (l *sessionLifecycle) beginSessionChange(action string, kind sessionChangeKind) bool {
	if kind == editSession && l.runs.observing() {
		l.status.warn(errRunFirst.Error())
		return false
	}
	if err := l.runs.detachBlocker(); err != nil {
		l.status.warn(err.Error())
		return false
	}
	if l.tasks.operations.Active(sessionChangeOperation) {
		l.status.warn(sessionChangeOperation.busy().Error())
		return false
	}
	l.tasks.operations.Cancel(runtimeStatusOperation)
	l.sessions.dismissCatalog()
	baseline, err := l.composer.unsentDraft()
	if err != nil {
		warnFailed(l.status, action, err)
		return false
	}
	if err := l.composer.saveDraft(baseline); err != nil {
		l.report(workbenchDraft, err)
		warnFailed(l.status, action, fmt.Errorf("the draft cannot be saved: %w", err))
		return false
	}
	l.report(workbenchDraft, nil)
	l.supersedeSessionRefresh()
	l.state.change = &sessionChange{baseline: baseline}
	return true
}

// Only the observation and the queue behind the Run can move. Starts,
// cancellations and decisions still need the current session's authoring and
// settlement paths.
func (r *runs) detachBlocker() error {
	if r.cancelPending() {
		return errors.New("wait until the run has stopped")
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
	return nil
}

func (l *sessionLifecycle) runSessionChangeStep[T any](doing string, work func(context.Context) (T, error), apply func(T, error)) {
	settle := func(result T, err error) {
		l.status.tell("")
		apply(result, err)
	}
	if !l.tasks.announcing(l.status, doing).sessionFence(sessionChangeOperation, work, settle) {
		var zero T
		settle(zero, sessionChangeOperation.busy())
	}
}

func (l *sessionLifecycle) cancelSessionChange() bool {
	if !l.tasks.operations.Cancel(sessionChangeOperation) {
		return false
	}
	if receipt := l.state.change.receipt; receipt == nil {
		l.status.tell("stopped waiting for the session change")
	} else {
		l.abandonSessionOpening()
		l.status.tell(receipt.summary() + " · not opened")
	}
	l.settleSessionChange(nil)
	return true
}

// abandonSessionOpening leaves the last snapshot on the page, which a change of
// the same session has outdated.
func (l *sessionLifecycle) abandonSessionOpening() {
	if l.state.change.receipt.session.ID == l.state.current.ID {
		l.state.invalidate()
	}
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

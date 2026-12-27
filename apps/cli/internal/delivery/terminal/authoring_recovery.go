package terminal

import (
	"context"
	"errors"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
)

// restoreSessionOutbox settles what an earlier visit sent without an answer.
// The queue goes on after that.
func (l *sessionLifecycle) restoreSessionOutbox() {
	l.steering.deliverSaved()
	l.runs.restorePendingAnswers()
	l.runs.syncQueue()
	id := l.state.Info.ID
	start, sent := l.queue.PendingStart(id)
	switch {
	case !sent:
		l.runs.drainQueue()
	case start.Cancellation != nil:
		l.runs.reconcileCanceledStart(start)
	default:
		l.reconcileStart(id, start)
	}
}

// The lookup belongs to the original queue across visits. Its result can
// reach the attached terminal or the same queue running in the background.
func (l *sessionLifecycle) reconcileStart(id string, start workbench.PendingStart) {
	l.tasks.application(pendingRunRecoveryOperation.forTarget(id), l.runs.withdrawStart(start), func(_ runworkflow.Admission, err error) {
		if l.state.Info.ID == id && l.state.missing {
			if err := l.runs.finishWithdrawal(start.Prompt.ID, err); err != nil {
				l.runs.fail(err)
				return
			}
			l.settleDeletedSteer()
			return
		}
		switch {
		case err == nil:
			_, err = l.queue.Settle(id, start.Prompt.ID)
		case !errors.Is(err, mutation.ErrOutcomeUnknown):
			err = l.queue.Requeue(id, start.Prompt.ID)
		}
		if l.state.Info.ID != id {
			l.sessions.resumeDelivery(id, err)
			return
		}
		if err != nil {
			l.runs.fail(err)
			return
		}
		l.runs.syncQueue()
		l.runs.drainQueue()
	})
}

// Deletion requires an idle Session. It ends any local stop, but does
// not say whether a Start or steer reached Runtime before the deletion.
func (l *sessionLifecycle) replaceDeletedSession() {
	l.state.missing = true
	if _, err := l.runs.cancelPreparation(); err != nil {
		l.runs.fail(err)
		return
	}
	l.tasks.operations.CancelSession()
	l.tasks.operations.Cancel(cancelRunOperation)
	l.runs.execution.pendingCancel = nil
	id := l.state.Info.ID
	l.tasks.operations.Cancel(steerRunOperation.forTarget(id))
	if start, sent := l.queue.PendingStart(id); sent {
		l.reconcileStart(id, start)
		return
	}
	l.settleDeletedSteer()
}

func (l *sessionLifecycle) settleDeletedSteer() {
	id := l.state.Info.ID
	steer, pending := l.workbench.PendingSteer(id)
	if !pending {
		l.startSessionInWorkspace(l.state.Workspace.Path)
		return
	}
	l.tasks.application(steerRunOperation.forTarget(id), retry.UntilReached(func(ctx context.Context) (runworkflow.Admission, error) {
		return runworkflow.WithdrawSteer(ctx, l.runtime, steer)
	}), func(_ runworkflow.Admission, err error) {
		if errors.Is(err, mutation.ErrOutcomeUnknown) {
			l.runs.fail(err)
			return
		}
		// Only the command receipt can distinguish a missed message from
		// one that was accepted and then removed with its Session.
		l.steering.record(steer, nil, func() {
			if err != nil && l.composer.vacant() {
				l.composer.replaceDraft(steer.Prompt.Message)
			}
			l.startSessionInWorkspace(l.state.Workspace.Path)
		})
	})
}

// Saved answers never go out by themselves, because the requests may have been
// waiting for long.
func (r *runs) restorePendingAnswers() {
	pending, found := r.workbench.PendingAnswers(r.session.Info.ID)
	if !found {
		return
	}
	decisions, current := pending.Decisions(r.session.Interrupts)
	if !current {
		r.settleAnswers(pending.ID)
		return
	}
	r.tasks.session(answerRunOperation, retry.UntilReached(func(ctx context.Context) (runworkflow.Admission, error) {
		return runworkflow.WithdrawAnswers(ctx, r.runtime, pending)
	}), func(_ runworkflow.Admission, err error) {
		r.settleAnswers(pending.ID)
		if err != nil {
			reason := "Not sent yet"
			if errors.Is(err, mutation.ErrOutcomeUnknown) {
				reason = "It is not known whether they arrived: " + err.Error()
			}
			r.reopenReview(answeredReview(decisions), reason)
		}
	})
}

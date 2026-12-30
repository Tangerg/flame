package terminal

import (
	"context"
	"errors"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// restoreSessionOutbox settles what an earlier visit sent without an answer.
// The queue goes on after that.
func (l *sessionLifecycle) restoreSessionOutbox() {
	l.steering.deliverSaved()
	l.runs.restorePendingAnswers()
	l.runs.syncQueue()
	id := l.session.Info.ID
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
	slot := pendingRunRecoveryOperation.forTarget(id)
	l.tasks.application(slot, l.runs.withdrawStart(start), func(_ protocol.RunAdmission, result error) {
		if errors.Is(result, mutation.ErrOutcomeUnknown) {
			l.finishStartRecovery(id, result)
			return
		}
		commit := func() error {
			if l.session.Info.ID == id && l.session.missing {
				return l.runs.finishWithdrawal(start.Prompt.ID, result)
			}
			if result != nil {
				return l.queue.Requeue(id, start.Prompt.ID)
			}
			_, err := l.queue.Settle(id, start.Prompt.ID)
			return err
		}
		if err := l.tasks.commitDelivery(slot, commit, func() { l.finishStartRecovery(id, nil) }); err != nil {
			if l.session.Info.ID == id {
				l.report(workbenchRunOutbox, err)
			} else {
				warnFailed(l.sessions, "record an agent's prompt", err)
			}
		}
	})
}

func (l *sessionLifecycle) finishStartRecovery(id string, err error) {
	switch {
	case l.session.Info.ID != id:
		l.sessions.resumeDelivery(id, err)
	case err != nil:
		l.runs.fail(err)
	case l.session.missing:
		l.settleDeletedSteer()
	default:
		l.report(workbenchRunOutbox, nil)
		l.runs.syncQueue()
		l.runs.drainQueue()
	}
}

// Deletion requires an idle Session. It ends any local stop, but does
// not say whether a Start or steer reached Runtime before the deletion.
func (l *sessionLifecycle) replaceDeletedSession() {
	l.session.missing = true
	if _, err := l.runs.cancelPreparation(); err != nil {
		l.runs.fail(err)
		return
	}
	l.tasks.operations.CancelSession()
	l.tasks.operations.Cancel(cancelRunOperation)
	l.runs.execution.pendingCancel = nil
	id := l.session.Info.ID
	l.tasks.operations.Cancel(steerRunOperation.forTarget(id))
	if start, sent := l.queue.PendingStart(id); sent {
		l.reconcileStart(id, start)
		return
	}
	l.settleDeletedSteer()
}

func (l *sessionLifecycle) settleDeletedSteer() {
	id := l.session.Info.ID
	steer, pending := l.workbench.PendingSteer(id)
	if !pending {
		l.startSessionInWorkspace(l.session.Workspace.Path)
		return
	}
	l.tasks.application(steerRunOperation.forTarget(id), retry.UntilReached(func(ctx context.Context) (protocol.RunAdmission, error) {
		return runworkflow.WithdrawSteer(ctx, l.runtime, steer)
	}), func(_ protocol.RunAdmission, err error) {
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
			l.startSessionInWorkspace(l.session.Workspace.Path)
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
	r.tasks.session(answerRunOperation, retry.UntilReached(func(ctx context.Context) (protocol.RunAdmission, error) {
		return runworkflow.WithdrawAnswers(ctx, r.runtime, pending)
	}), func(_ protocol.RunAdmission, err error) {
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

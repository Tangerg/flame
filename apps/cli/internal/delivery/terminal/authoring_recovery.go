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
func (r *runs) restoreSessionOutbox() {
	r.steering.deliverSaved()
	r.restorePendingAnswers()
	r.restorePendingStart()
}

func (r *runs) restorePendingStart() {
	r.syncQueue()
	start, sent := r.queue.PendingStart(r.session.Info.ID)
	switch {
	case !sent:
		r.drainQueue()
	case start.Cancellation != nil:
		r.reconcileCanceledStart(start)
	default:
		r.reconcileStart(start)
	}
}

func (r *runs) reconcileStart(start workbench.PendingStart) {
	r.withdrawStart(start, func(_ runworkflow.Admission, err error) {
		switch {
		case err == nil:
			err = r.retirePrompt(start.Prompt.ID)
		case !errors.Is(err, mutation.ErrOutcomeUnknown):
			// Nobody has seen it refused, so it is sent once more.
			err = r.queue.Requeue(r.session.Info.ID, start.Prompt.ID)
		}
		if err != nil {
			r.fail(err)
			return
		}
		r.syncQueue()
		r.drainQueue()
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

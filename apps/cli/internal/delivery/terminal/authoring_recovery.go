package terminal

import (
	"context"
	"errors"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

// restoreSessionOutbox settles what an earlier visit sent without an answer.
// The queue goes on after that.
func (r *runs) restoreSessionOutbox() {
	r.steering.deliverSaved()
	r.restorePendingResume()
	r.restorePendingRuns()
}

func (r *runs) restorePendingRuns() {
	r.syncQueue()
	head, found := r.queue.Head(r.session.current.ID)
	switch {
	case !found:
	case head.Dispatch == nil:
		r.drainQueue()
	case head.Cancellation() != nil:
		r.reconcileCanceledStart(head)
	default:
		r.reconcilePendingRun(head)
	}
}

func (r *runs) reconcilePendingRun(pending workbench.PendingRun) {
	command := pending.Command
	r.withdrawStart(pending, func(_ runworkflow.Opening, err error) {
		switch {
		case err == nil, errors.Is(err, conversation.ErrOpeningRetired):
			err = r.retireQueuedCommand(command.SessionID, command.CommandID)
		case !mutation.OutcomeUnknown(err):
			// Nobody has seen it refused, so it is sent once more.
			err = r.queue.RequeueDispatch(command.SessionID, command.CommandID)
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
func (r *runs) restorePendingResume() {
	pending, ok := r.workbench.PendingResume(r.session.current.ID)
	if !ok {
		return
	}
	r.tasks.session(resumeRecoveryOperation, retry.UntilReached(func(ctx context.Context) (runworkflow.Opening, error) {
		return runworkflow.WithdrawResume(ctx, r.runtime, pending, r.replayPolicy)
	}), func(_ runworkflow.Opening, err error) {
		r.settleAcknowledgedResume(pending.CommandID)
		if err == nil || errors.Is(err, conversation.ErrOpeningRetired) {
			return
		}
		current := r.execution.conversation
		if current.ValidateInterruptReview(pending.RunID, pending.Decisions.Interrupts()) == nil {
			r.reopenReview(answeredReview(pending.Decisions), "Not sent yet")
		} else if current.Phase() == conversation.Waiting && r.prompts.review == nil {
			r.openInterrupts(current.Interrupts())
		}
	})
}

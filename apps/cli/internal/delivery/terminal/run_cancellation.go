package terminal

import (
	"context"
	"errors"
	"fmt"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	runtimeControlTimeout              = 5 * time.Second
	unconfirmedStartCancellationReason = "canceled while start delivery was unconfirmed"
)

func (r *runs) cancel() {
	id := r.session.current.ID
	steering := r.preparingSteer()
	if r.tasks.operations.Cancel(inputPreparationOperation) {
		if prompt := r.queue.View(id).Sending; prompt != nil && !steering {
			r.takeBack(prompt.ID)
		}
		return
	}
	if r.stopping() || !r.execution.conversation.Busy() {
		return
	}
	if runID := r.execution.cancelTarget(); runID != "" {
		r.prompts.suspend()
		r.cancelRuntime(conversation.CancelRun{SessionKey: r.session.current.Key(), RunID: runID, Reason: "canceled by the terminal user"})
		return
	}
	start, err := r.queue.StageCancellation(id, r.runtime.NewCommand())
	if err != nil {
		warnFailed(r.status, "stop the run", err)
		return
	}
	r.dropStream()
	r.status.active(statusStopping)
	r.syncAnimation()
	r.reconcileCanceledStart(start)
}

// withdrawStart finds out what became of a prompt that was sent without an
// answer, and keeps it from starting later.
func (r *runs) withdrawStart(start workbench.PendingStart, settle func(runworkflow.Admission, error)) {
	r.tasks.session(pendingRunRecoveryOperation, retry.UntilReached(func(ctx context.Context) (runworkflow.Admission, error) {
		return runworkflow.WithdrawStart(ctx, r.runtime, start)
	}), settle)
}

func (r *runs) reconcileCanceledStart(start workbench.PendingStart) {
	r.withdrawStart(start, func(admitted runworkflow.Admission, err error) {
		switch {
		case err == nil && !admitted.Retired:
			r.startCancellation(r.openingCancellation(start, admitted.RootRunID))
		case err == nil:
			r.fail(r.forgetStart(start.Prompt.ID))
		case errors.Is(err, mutation.ErrOutcomeUnknown):
			r.fail(err)
		default:
			r.takeBack(start.Prompt.ID)
		}
	})
}

// takeBack returns a prompt that was stopped before it became a Run. The
// history keeps it when the composer is in use.
func (r *runs) takeBack(prompt authoring.PromptID) {
	returned, err := r.returnToComposer(prompt)
	if err == nil && !returned {
		err = r.retirePrompt(prompt)
	}
	if err != nil {
		r.queue.ReleasePreparation(r.session.current.ID)
	}
	r.syncQueue()
	r.withdrawPrompt()
	if err != nil {
		r.fail(fmt.Errorf("take back the prompt: %w", err))
		return
	}
	r.drainQueue()
}

type pendingCancellation struct {
	request conversation.CancelRun
	// opening is the prompt that this terminal started the Run with.
	opening authoring.PromptID
	// original was recorded before anybody saw the Run.
	original *mutation.Command
}

func (r *runs) openingCancellation(start workbench.PendingStart, runID string) pendingCancellation {
	return pendingCancellation{
		request:  conversation.CancelRun{SessionKey: r.session.current.Key(), RunID: runID, Reason: unconfirmedStartCancellationReason},
		opening:  start.Prompt.ID,
		original: start.Cancellation,
	}
}

func (r *runs) cancelRuntime(target conversation.CancelRun) {
	pending := pendingCancellation{request: target}
	if opening := r.execution.opening; opening != nil && opening.RunID == target.RunID {
		pending.opening = opening.Prompt
	}
	r.startCancellation(pending)
}

func (r *runs) startCancellation(pending pendingCancellation) {
	r.execution.pendingCancel = &pending
	r.status.active(statusStopping)
	r.tasks.application(cancelRunOperation, func(ctx context.Context) (protocol.Cancellation, error) {
		return r.stopRun(ctx, pending)
	}, func(receipt protocol.Cancellation, err error) {
		r.handleRuntimeCancellation(&pending, receipt, err)
	})
}

func (r *runs) stopRun(ctx context.Context, pending pendingCancellation) (protocol.Cancellation, error) {
	return retry.UntilReached(func(ctx context.Context) (protocol.Cancellation, error) {
		return r.submitCancellation(ctx, pending)
	})(ctx)
}

func (r *runs) submitCancellation(ctx context.Context, pending pendingCancellation) (protocol.Cancellation, error) {
	attempt, cancel := context.WithTimeout(ctx, runtimeControlTimeout)
	defer cancel()
	receipt, err := r.sendCancellation(attempt, pending)
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		// Silence decides nothing about the Run.
		err = fmt.Errorf("%w: no answer within %s", conversation.ErrDisconnected, runtimeControlTimeout)
	}
	return receipt, err
}

func (r *runs) sendCancellation(ctx context.Context, pending pendingCancellation) (protocol.Cancellation, error) {
	if pending.original == nil {
		return r.runtime.CancelRun(ctx, pending.request)
	}
	return r.runtime.CancelOpeningRun(ctx, pending.request, *pending.original)
}

func (r *runs) handleRuntimeCancellation(
	pending *pendingCancellation,
	receipt protocol.Cancellation,
	err error,
) {
	if r.link.terminalClosed() || r.execution.pendingCancel != pending || !r.releaseCancellation(pending) {
		return
	}
	current := r.conversation()
	active, observed := current.CurrentRun()
	if observed && active.ID != pending.request.RunID {
		return
	}
	if observed && active.Status == protocol.RunStatusFinished {
		// The ordered watch settled the Run before the command replied.
		r.drainQueue()
		return
	}
	r.execution.opening = nil
	if err != nil {
		if current.Phase() == conversation.Waiting {
			r.awaitAnswers()
		} else if observed {
			r.showRunProgress(active)
		}
		warnFailed(r.status, "stop the run", err)
	}
	// Only the Runtime's outcome ends observation, including when completion won
	// the cancellation race. An opening without its first observation needs a
	// fresh snapshot to attach to the stopping Run or discover its final outcome.
	if receipt.Outcome != nil || !observed {
		r.dropStream()
	}
	r.syncAnimation()
	if !r.following() {
		r.sessions.refreshInvalidatedSession(refreshSettlingRun)
	}
}

// A terminal observation also releases the local stop, even when its reply
// is lost. It never settles an unconfirmed write in the command journal.
func (r *runs) releaseCancellation(pending *pendingCancellation) bool {
	r.execution.pendingCancel = nil
	if pending.request.SessionKey != r.session.current.Key() {
		return false
	}
	if err := r.retireCanceledRuntimeOwnership(pending.request.RunID, pending.opening); err != nil {
		r.report(workbenchCancellationOwnership, err)
		r.retryCanceledRuntimeOwnership(pending.request.RunID, pending.opening)
	} else {
		r.report(workbenchCancellationOwnership, nil)
	}
	return true
}

func (r *runs) retireCanceledRuntimeOwnership(runID string, opening authoring.PromptID) error {
	id := r.session.current.ID
	var err error
	if answers, found := r.workbench.PendingAnswers(id); found && answers.RunID == runID {
		err = r.workbench.RetireAnswers(id, answers.ID)
	}
	if opening != "" {
		err = errors.Join(err, r.retirePrompt(opening))
	}
	return err
}

// Closing the terminal leaves one attempt to stop what the user has stopped.
func (r *runs) cancelRuntimeNow(ownerCtx context.Context, pending pendingCancellation) error {
	_, err := r.submitCancellation(context.WithoutCancel(ownerCtx), pending)
	return err
}

func (r *runs) cancelOpeningRunNow(ownerCtx context.Context, start workbench.PendingStart) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ownerCtx), runtimeControlTimeout)
	defer cancel()
	admitted, err := runworkflow.WithdrawStart(ctx, r.runtime, start)
	if errors.Is(err, mutation.ErrOutcomeUnknown) {
		return err
	}
	if err == nil && !admitted.Retired {
		if err := r.cancelRuntimeNow(ctx, r.openingCancellation(start, admitted.RootRunID)); err != nil {
			return err
		}
	}
	return r.retirePrompt(start.Prompt.ID)
}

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

// Steers stay in the editor during preparation. A prompt has already
// left it, so withdrawing the upload must also take the prompt back.
func (r *runs) cancelPreparation() (bool, error) {
	canceled := r.tasks.operations.Cancel(inputPreparationOperation)
	if canceled && r.session.starting {
		if prompt := r.queue.View(r.session.Info.ID).Sending; prompt != nil {
			return true, r.takeBack(prompt.ID)
		}
	}
	return canceled, nil
}

func (r *runs) cancel() {
	if canceled, err := r.cancelPreparation(); canceled {
		r.fail(err)
		return
	}
	if r.session.missing || r.stopping() || !r.session.busy() {
		return
	}
	if runID := r.cancelTarget(); runID != "" {
		r.prompts.suspend()
		r.cancelRuntime(r.session.CancelRequest(runID, "canceled by the terminal user"))
		return
	}
	start, err := r.queue.StageCancellation(r.session.Info.ID, r.runtime.NewCommand())
	if err != nil {
		warnFailed(r.status, "stop the run", err)
		return
	}
	r.tasks.operations.Cancel(startRunOperation)
	r.status.active(statusStopping)
	r.syncAnimation()
	r.reconcileCanceledStart(start)
}

// withdrawStart finds out what became of a prompt that was sent without an
// answer, and keeps it from starting later.
func (r *runs) withdrawStart(start workbench.PendingStart) func(context.Context) (protocol.RunAdmission, error) {
	return retry.UntilReached(func(ctx context.Context) (protocol.RunAdmission, error) {
		return runworkflow.WithdrawStart(ctx, r.runtime, start)
	})
}

func (r *runs) reconcileCanceledStart(start workbench.PendingStart) {
	r.tasks.session(pendingRunRecoveryOperation.forTarget(r.session.Info.ID), r.withdrawStart(start), func(admitted protocol.RunAdmission, err error) {
		if err == nil && !admitted.Retired && admitted.SessionKey == r.session.Info.Key() {
			r.execution.opening = &openingReceipt{RunID: admitted.RunID, Prompt: start.Prompt.ID}
			r.startCancellation(r.openingCancellation(start, admitted.RunID))
			return
		}
		r.fail(r.finishWithdrawal(start.Prompt.ID, err))
	})
}

// A deleted Session and a removed Run both leave nothing to stop.
// Only a definitive refusal gives the user the prompt back.
func (r *runs) finishWithdrawal(prompt authoring.PromptID, err error) error {
	switch {
	case err == nil:
		return r.forgetStart(prompt)
	case errors.Is(err, mutation.ErrOutcomeUnknown):
		return err
	default:
		return r.takeBack(prompt)
	}
}

// takeBack returns a prompt that was stopped before it became a Run. The
// history keeps it when the composer is in use.
func (r *runs) takeBack(prompt authoring.PromptID) error {
	returned, err := r.returnToComposer(prompt)
	if err == nil && !returned {
		err = r.retirePrompt(prompt)
	}
	if err != nil {
		r.queue.ReleasePreparation(r.session.Info.ID)
	}
	r.syncQueue()
	r.withdrawPrompt()
	if err != nil {
		return fmt.Errorf("take back the prompt: %w", err)
	}
	r.drainQueue()
	return nil
}

type pendingCancellation struct {
	request protocol.CancelRunRequest
	// opening is the prompt that this terminal started the Run with.
	opening authoring.PromptID
	// original was recorded before anybody saw the Run.
	original *mutation.Command
}

func (r *runs) openingCancellation(start workbench.PendingStart, runID string) pendingCancellation {
	return pendingCancellation{
		request:  r.session.CancelRequest(runID, unconfirmedStartCancellationReason),
		opening:  start.Prompt.ID,
		original: start.Cancellation,
	}
}

func (r *runs) cancelRuntime(target protocol.CancelRunRequest) {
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
	}, func(_ protocol.Cancellation, err error) {
		r.handleRuntimeCancellation(&pending, err)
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

func (r *runs) handleRuntimeCancellation(pending *pendingCancellation, err error) {
	if r.link.terminalClosed() || r.execution.pendingCancel != pending || !r.releaseCancellation(pending) {
		return
	}
	r.releaseObservedOpening()
	current := r.session
	active, observed := current.currentRun()
	if observed && active.ID != pending.request.RunID {
		return
	}
	if observed && active.Status == protocol.RunStatusFinished {
		// The ordered watch settled the Run before the command replied.
		r.drainQueue()
		return
	}
	if err != nil {
		if current.waiting() {
			r.awaitAnswers()
		} else if observed {
			r.showRunProgress(active)
		}
		warnFailed(r.status, "stop the run", err)
	}
	r.syncAnimation()
}

// A terminal observation also releases the local stop, even when its reply
// is lost. It never settles an unconfirmed write in the command journal.
func (r *runs) releaseCancellation(pending *pendingCancellation) bool {
	r.execution.pendingCancel = nil
	if pending.request.SessionKey != r.session.Info.Key() {
		return false
	}
	if pending.opening == "" {
		return true
	}
	if err := r.retirePrompt(pending.opening); err != nil {
		r.report(workbenchCanceledStart, err)
		r.retryCanceledStart(pending.request.RunID, pending.opening)
	} else {
		r.report(workbenchCanceledStart, nil)
	}
	return true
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
	if err == nil && !admitted.Retired && admitted.SessionKey == r.session.Info.Key() {
		if err := r.cancelRuntimeNow(ctx, r.openingCancellation(start, admitted.RunID)); err != nil {
			return err
		}
	}
	return r.retirePrompt(start.Prompt.ID)
}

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
		if head, found := r.queue.Head(id); found && !steering {
			r.takeBack(head.Command)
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
	pending, err := r.stageOpeningCancellation()
	if err != nil {
		r.link.message("could not stop: " + err.Error())
		return
	}
	r.dropStream()
	r.status.active(statusStopping)
	r.syncAnimation()
	r.reconcileCanceledStart(pending)
}

func (r *runs) stageOpeningCancellation() (workbench.PendingRun, error) {
	head, found := r.queue.Head(r.session.current.ID)
	if !found {
		return workbench.PendingRun{}, errors.New("the prompt being sent is gone")
	}
	replay, err := r.replayPolicy.NewGuard()
	if err != nil {
		return workbench.PendingRun{}, err
	}
	return r.queue.StageCancellation(r.session.current.ID, head.Command.CommandID, replay)
}

// withdrawStart finds out what became of a prompt that was sent without an
// answer, and keeps it from starting later.
func (r *runs) withdrawStart(pending workbench.PendingRun, settle func(runworkflow.Opening, error)) {
	r.tasks.session(pendingRunRecoveryOperation, retry.UntilReached(func(ctx context.Context) (runworkflow.Opening, error) {
		return runworkflow.WithdrawStart(ctx, r.runtime, pending, r.replayPolicy)
	}), settle)
}

func (r *runs) reconcileCanceledStart(pending workbench.PendingRun) {
	r.withdrawStart(pending, func(opened runworkflow.Opening, err error) {
		switch {
		case err == nil:
			r.startCancellation(r.openingCancellation(pending, opened.RootRunID))
			return
		case errors.Is(err, conversation.ErrOpeningRetired):
			err = r.forgetStart(pending.Command)
		case !mutation.OutcomeUnknown(err):
			r.takeBack(pending.Command)
			return
		}
		r.fail(err)
	})
}

// takeBack returns a prompt that was stopped before it became a Run. The
// history keeps it when the composer is in use.
func (r *runs) takeBack(command authoring.RunDraft) {
	returned, err := r.returnToComposer(command)
	if err == nil && !returned {
		err = r.retireQueuedCommand(command.SessionID, command.CommandID)
	}
	if err != nil {
		r.queue.ReleasePreparation(command.SessionID)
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
	request          conversation.CancelRun
	openingCommandID authoring.CommandID
	original         *workbench.StartCancellation
}

func (r *runs) openingCancellation(pending workbench.PendingRun, runID string) pendingCancellation {
	return pendingCancellation{
		request:          conversation.CancelRun{SessionKey: r.session.current.Key(), RunID: runID, Reason: unconfirmedStartCancellationReason},
		openingCommandID: pending.Command.CommandID,
		original:         pending.Cancellation(),
	}
}

func (r *runs) cancelRuntime(target conversation.CancelRun) {
	r.startCancellation(pendingCancellation{request: target, openingCommandID: r.openingCommandForRun(target.RunID)})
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

// stopRun asks until the Runtime answers for the Run as it is then. One that
// moved on meanwhile refuses the request, and the user still wants it stopped.
func (r *runs) stopRun(ctx context.Context, pending pendingCancellation) (protocol.Cancellation, error) {
	for refusals := 1; ; refusals++ {
		receipt, err := retry.UntilReached(func(ctx context.Context) (protocol.Cancellation, error) {
			return r.submitCancellation(ctx, pending)
		})(ctx)
		if !errors.Is(err, protocol.ErrConditionStale) {
			return receipt, err
		}
		// The refusal stays with the key of a saved request.
		pending.original = nil
		if err := runtimeRecoveryBackoff.Wait(ctx, refusals); err != nil {
			return protocol.Cancellation{}, err
		}
	}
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
	original := pending.original
	if original == nil {
		return r.runtime.CancelRun(ctx, pending.request)
	}
	mode, err := r.replayPolicy.Delivery(original.Replay, true)
	if err != nil {
		return protocol.Cancellation{}, err
	}
	if err := r.workbench.CancellationReady(original.CommandID); err != nil {
		return protocol.Cancellation{}, err
	}
	return r.runtime.CancelOpeningRun(ctx, pending.request, original.CommandID, mode)
}

// canceledRunEnded tells whether the Run is over, whichever way it ended.
func canceledRunEnded(receipt protocol.Cancellation, err error) (bool, error) {
	switch {
	case errors.Is(err, conversation.ErrRunFinished), errors.Is(err, protocol.ErrRunNotCancellable):
		return true, nil
	case errors.Is(err, protocol.ErrRunStopping):
		return false, nil
	case err != nil:
		return false, err
	case receipt.Outcome != nil:
		return true, nil
	case receipt.State == protocol.CancellationRequested, receipt.State == protocol.CancellationAlreadyStopping:
		return false, nil
	default:
		return false, conversation.ErrIncompatibleRuntime
	}
}

func (r *runs) handleRuntimeCancellation(
	pending *pendingCancellation,
	receipt protocol.Cancellation,
	err error,
) {
	if r.link.terminalClosed() || r.execution.pendingCancel != pending || !r.releaseCancellation(pending) {
		return
	}
	ended, err := canceledRunEnded(receipt, err)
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
		r.link.message("could not stop the run: " + err.Error())
		if observed {
			r.showRunProgress(active)
		}
	}
	// Only the Runtime's outcome ends observation, including when completion won
	// the cancellation race. An opening without its first observation needs a
	// fresh snapshot to attach to the stopping Run or discover its final outcome.
	if ended || !observed {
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
	if err := r.retireCanceledRuntimeOwnership(pending.request.RunID, pending.openingCommandID); err != nil {
		failure := fmt.Errorf("retire canceled runtime ownership: %w", err)
		r.report(workbenchCancellationOwnership, failure)
		r.link.message("could not " + failure.Error())
		r.retryCanceledRuntimeOwnership(pending.request.RunID, pending.openingCommandID)
	} else {
		r.report(workbenchCancellationOwnership, nil)
	}
	return true
}

func (r *runs) openingCommandForRun(runID string) authoring.CommandID {
	if r.execution.opening == nil || runID != r.execution.opening.RunID {
		return ""
	}
	return r.execution.opening.CommandID
}

func (r *runs) retireCanceledRuntimeOwnership(runID string, openingCommandID authoring.CommandID) error {
	var err error
	if pending, ok := r.workbench.PendingResume(r.session.current.ID); ok && pending.RunID == runID {
		err = r.workbench.RetirePendingResume(r.session.current.ID, pending.CommandID)
	}
	if openingCommandID != "" {
		err = errors.Join(err, r.retireQueuedCommand(r.session.current.ID, openingCommandID))
	}
	return err
}

// Closing the terminal leaves one attempt to stop what the user has stopped.
func (r *runs) cancelRuntimeNow(ownerCtx context.Context, pending pendingCancellation) error {
	receipt, err := r.submitCancellation(context.WithoutCancel(ownerCtx), pending)
	_, err = canceledRunEnded(receipt, err)
	return err
}

func (r *runs) cancelOpeningRunNow(ownerCtx context.Context, pending workbench.PendingRun) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ownerCtx), runtimeControlTimeout)
	defer cancel()
	opened, err := runworkflow.WithdrawStart(ctx, r.runtime, pending, r.replayPolicy)
	switch {
	case err == nil:
		if err := r.cancelRuntimeNow(ctx, r.openingCancellation(pending, opened.RootRunID)); err != nil {
			return err
		}
	case mutation.OutcomeUnknown(err):
		return err
	}
	return r.retireQueuedCommand(pending.Command.SessionID, pending.Command.CommandID)
}

package terminal

import (
	"context"
	"errors"
	"fmt"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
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
	if r.prompts.decline() {
		return
	}
	if r.tasks.operations.Active(inputPreparationOperation) {
		r.tasks.operations.Cancel(inputPreparationOperation)
		r.queue.ReleasePreparation(r.session.current.ID)
		r.syncQueue()
		r.link.message("input preparation canceled; the prompt remains editable")
		return
	}
	if r.execution.pendingCancel != nil {
		r.status.doing = "retrying cancellation"
		r.startCancellation(*r.execution.pendingCancel)
		return
	}
	if !r.execution.conversation.Busy() {
		return
	}
	if runID := r.execution.cancelTarget(); runID != "" {
		r.status.doing = statusCanceling
		r.cancelRuntime(conversation.CancelRun{SessionKey: r.session.current.Key(), RunID: runID, Reason: "canceled by the terminal user"})
		return
	}
	pending, staged, err := r.stageOpeningCancellation()
	if err != nil {
		r.link.message("could not preserve cancellation of unconfirmed run: " + err.Error())
		return
	}
	if !staged {
		return
	}
	r.dropStream()
	if err := r.execution.conversation.StopStarting(); err != nil {
		r.fail(err)
		return
	}
	r.status.note("stop requested · reconciling runtime delivery")
	r.syncAnimation()
	r.reconcileCanceledStart(pending)
}

func (r *runs) stageOpeningCancellation() (workbench.PendingRun, bool, error) {
	sessionID := r.session.current.ID
	head, found := r.queue.Head(sessionID)
	if !found || head.Dispatch == nil {
		return workbench.PendingRun{}, false, nil
	}
	if head.Cancellation() != nil {
		return head, true, nil
	}
	replay, err := r.replayPolicy.NewGuard()
	if err != nil {
		return workbench.PendingRun{}, false, err
	}
	pending, err := r.queue.StageCancellation(sessionID, head.Command.CommandID, replay)
	return pending, err == nil, err
}

func (r *runs) reconcileCanceledStart(pending workbench.PendingRun) {
	r.tasks.session(pendingRunRecoveryOperation, func(ctx context.Context) (runworkflow.Opening, error) {
		return runworkflow.RecoverPendingStart(ctx, r.runtime, pending, r.replayPolicy)
	}, func(opened runworkflow.Opening, err error) {
		if r.link.terminalClosed() || r.session.current.ID != pending.Command.SessionID {
			return
		}
		if errors.Is(err, conversation.ErrOpeningRetired) {
			if err := r.retireCanceledStart(pending); err != nil {
				r.fail(err)
			}
			return
		}
		if err != nil {
			if mutation.OutcomeUnknown(err) {
				r.fail(fmt.Errorf("reconcile canceled start: %w", err))
				return
			}
			if retireErr := r.retireCanceledStart(pending); retireErr != nil {
				r.fail(errors.Join(err, retireErr))
			}
			return
		}
		r.startCancellation(r.openingCancellation(pending, opened.RootRunID))
	})
}

func (r *runs) retireCanceledStart(pending workbench.PendingRun) error {
	if err := r.retireQueuedCommand(pending.Command.SessionID, pending.Command.CommandID); err != nil {
		return fmt.Errorf("retire canceled start: %w", err)
	}
	r.status.note("prompt withdrawn")
	r.drainQueue()
	return nil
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
	r.tasks.application(cancelRunOperation, func(ctx context.Context) (protocol.Cancellation, error) {
		return r.submitCancellation(ctx, pending)
	}, func(receipt protocol.Cancellation, err error) {
		r.handleRuntimeCancellation(&pending, receipt, err)
	})
}

func (r *runs) submitCancellation(ctx context.Context, pending pendingCancellation) (protocol.Cancellation, error) {
	ctx, cancel := context.WithTimeout(ctx, runtimeControlTimeout)
	defer cancel()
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

func cancellationStatus(receipt protocol.Cancellation, err error) (string, bool, error) {
	switch {
	case errors.Is(err, conversation.ErrRunFinished):
		return "run already finished", true, nil
	case errors.Is(err, protocol.ErrRunStopping):
		return "already stopping", false, nil
	case err != nil:
		return "", false, err
	case receipt.Outcome != nil:
		return outcomeActivity(conversation.Outcome(*receipt.Outcome)), true, nil
	case receipt.State == protocol.CancellationRequested:
		return "stop requested", false, nil
	case receipt.State == protocol.CancellationAlreadyStopping:
		return "already stopping", false, nil
	default:
		return "", false, conversation.ErrIncompatibleRuntime
	}
}

func (r *runs) handleRuntimeCancellation(
	pending *pendingCancellation,
	receipt protocol.Cancellation,
	err error,
) {
	if r.link.terminalClosed() || r.execution.pendingCancel != pending {
		return
	}
	status, ended, err := cancellationStatus(receipt, err)
	if err != nil {
		r.link.message("could not cancel run: " + err.Error())
		if !r.following() && pending.request.SessionKey == r.session.current.Key() {
			r.sessions.refreshInvalidatedSession(refreshSettlingRun)
		}
		return
	}
	if !r.releaseCancellation(pending) {
		return
	}
	current := r.conversation()
	if active, ok := current.CurrentRun(); ok {
		if active.ID != pending.request.RunID {
			return
		}
		if active.Status == protocol.RunStatusFinished {
			// The ordered watch settled the Run before the command replied.
			r.drainQueue()
			return
		}
	}
	r.execution.opening = nil
	// Acknowledgement retires the local command. Only the Runtime's outcome
	// ends observation, including when completion won the cancellation race.
	if ended {
		r.dropStream()
		r.status.note(status)
	} else {
		r.status.active(status)
		if current.RunID() == "" {
			// An opening without its first observation needs a fresh snapshot
			// to attach to the stopping Run or discover its final outcome.
			r.dropStream()
		}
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

func (r *runs) cancelRuntimeNow(ownerCtx context.Context, pending pendingCancellation) error {
	receipt, err := r.submitCancellation(context.WithoutCancel(ownerCtx), pending)
	_, _, err = cancellationStatus(receipt, err)
	return err
}

func (r *runs) cancelOpeningRunNow(ownerCtx context.Context, pending workbench.PendingRun) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ownerCtx), runtimeControlTimeout)
	defer cancel()
	opened, err := runworkflow.RecoverPendingStart(ctx, r.runtime, pending, r.replayPolicy)
	if errors.Is(err, conversation.ErrOpeningRetired) {
		return r.retireCanceledStart(pending)
	}
	if err != nil {
		if !mutation.OutcomeUnknown(err) {
			return r.retireCanceledStart(pending)
		}
		return fmt.Errorf("reconcile run start during terminal close: %w", err)
	}
	cancelErr := r.cancelRuntimeNow(ctx, r.openingCancellation(pending, opened.RootRunID))
	if cancelErr != nil {
		return fmt.Errorf("cancel run opened during terminal close: %w", cancelErr)
	}
	return r.retireCanceledStart(pending)
}

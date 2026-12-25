package terminal

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/core/term"
)

type runLink interface {
	message(label string)
	terminalClosed() bool
	raiseAttention(signal attentionSignal)
	refreshOpenTimeline()
}

type runSession interface {
	supersedeSessionRefresh()
	refreshInvalidatedSession(sessionRefresh)
	reconcileRunSnapshot(snapshot conversation.SessionSnapshot, previews *transcriptView, ended string) error
	presentRecorded()
}

type runs struct {
	execution executionState

	runtime      Runtime
	workbench    *workbench.Store
	queue        *workbench.Queue
	replayPolicy mutation.ReplayPolicy
	session      *sessionState
	tasks        taskRunner
	every        func(time.Duration, func()) func()
	setProgress  func(term.Progress)
	report       func(workbenchConcern, error)
	link         runLink
	sessions     runSession

	transcript  func() *transcriptView
	status      *statusView
	activity    *activityView
	prompts     *interruptPrompts
	steering    *steerDesk
	queueEditor *queueEditor
	composer    *promptComposer
}

func (r *runs) message(label string) { r.link.message(label) }

func (r *runs) conversation() *conversation.Conversation { return r.execution.conversation }

func (r *runs) observing() bool { return r.execution.conversation.Busy() || r.following() }

func (r *runs) blocksAdmission() bool { return r.observing() || r.execution.pendingCancel != nil }

func (r *runs) following() bool { return r.tasks.operations.Active(streamOperation) }

func (r *runs) restoreSnapshot(snapshot conversation.SessionSnapshot) error {
	return r.execution.conversation.RestoreSnapshot(snapshot)
}

func (r *runs) clearPresentation() { r.execution.conversation.ClearPresentation() }

func (r *runs) cancelPending() bool { return r.execution.pendingCancel != nil }

// stopUnconfirmed reports a stop that the Runtime has not answered, even for a
// prompt that is not a Run yet.
func (r *runs) stopUnconfirmed() bool {
	return r.cancelPending() || r.queue.DispatchCanceling(r.session.current.ID)
}

// stopping reports a Run that a stop is about to end, whoever asked for it.
func (r *runs) stopping() bool {
	current, _ := r.conversation().CurrentRun()
	return current.Stopping || r.stopUnconfirmed()
}

// preparingSteer reports a message whose files are being read. Its text is
// still in the composer.
func (r *runs) preparingSteer() bool {
	return r.tasks.operations.Active(inputPreparationOperation) && !r.transcript().echoed
}

func (r *runs) stoppable() bool {
	return r.execution.conversation.Busy() || r.tasks.operations.Active(inputPreparationOperation)
}

func (r *runs) adoptProjection(conversation *conversation.Conversation) {
	r.execution.conversation = conversation
	r.releaseObservedOpening()
}

// The start receipt is the only cancellation target between queue retirement
// and the first authoritative session observation.
func (r *runs) releaseObservedOpening() {
	opening := r.execution.opening
	if opening == nil {
		return
	}
	if current := r.execution.conversation; current.Busy() && current.RunID() == "" {
		return
	}
	if _, pending := r.queue.Dispatching(opening.SessionID); !pending {
		r.execution.opening = nil
	}
}

func (r *runs) switchProjection(conversation *conversation.Conversation) {
	r.execution.opening = nil
	r.adoptProjection(conversation)
}

func (r *runs) stopClock() {
	if r.execution.stopClock != nil {
		r.execution.stopClock()
		r.execution.stopClock = nil
	}
}

type shutdownCancellation uint8

const (
	shutdownOwesNothing shutdownCancellation = iota
	shutdownCancelsRun
	shutdownCancelsStart
)

type runShutdown struct {
	owes         shutdownCancellation
	cancellation pendingCancellation
	pendingStart workbench.PendingRun
}

func (r *runs) settleOpeningForShutdown() error {
	if r.blocksAdmission() || r.execution.opening == nil {
		return nil
	}
	opening := r.execution.opening
	if err := r.attemptQueuedDispatchSettlement(opening.SessionID, opening.CommandID); err != nil {
		return fmt.Errorf("settle acknowledged run start: %w", err)
	}
	return nil
}

func (r *runs) planShutdown(stageable bool) runShutdown {
	if pending := r.execution.pendingCancel; pending != nil {
		return runShutdown{owes: shutdownCancelsRun, cancellation: *pending}
	}
	if stageable {
		if pending, found := r.queue.Head(r.session.current.ID); found && pending.Cancellation() != nil {
			return runShutdown{owes: shutdownCancelsStart, pendingStart: pending}
		}
	}
	return runShutdown{}
}

func (r *runs) finishShutdown(ctx context.Context, plan runShutdown) error {
	switch plan.owes {
	case shutdownCancelsRun:
		if err := r.cancelRuntimeNow(ctx, plan.cancellation); err != nil {
			return unconfirmedStop(err)
		}
		return r.retireCanceledRuntimeOwnership(plan.cancellation.request.RunID, plan.cancellation.openingCommandID)
	case shutdownCancelsStart:
		if err := r.cancelOpeningRunNow(ctx, plan.pendingStart); err != nil {
			return unconfirmedStop(err)
		}
	}
	return nil
}

func unconfirmedStop(err error) error {
	return fmt.Errorf("the run may still be working, its stop is not confirmed: %w", err)
}

func (r *runs) resumeRestored(snapshot conversation.SessionSnapshot) {
	switch r.execution.conversation.Phase() {
	case conversation.Waiting:
		if r.prompts.review == nil {
			r.openInterrupts(r.execution.conversation.Interrupts())
		}
		r.observeCurrentRunStatus()
		r.status.note(statusWaitingForAnswers)
	case conversation.Running:
		active, ok := snapshot.ActiveRun()
		if !ok {
			r.fail(errors.New("session snapshot has a running conversation without an active run"))
			return
		}
		r.execution.clock.start(r.execution.conversation.Usage().Duration, time.Now())
		r.showRecoveredRunStatus(statusWorking, active)
		r.followRecoveredSession()
	case conversation.Idle:
		if r.execution.conversation.Outcome().Kind != "" {
			r.settleCurrentRunStatus()
		}
	default:
		r.fail(errors.New("session snapshot has an unknown conversation phase"))
	}
}

func (r *runs) showRecoveredRunStatus(label string, run conversation.Run) {
	r.status.observeRun(run)
	r.status.active(runActivity(run, label))
}

func runActivity(run conversation.Run, label string) string {
	if run.Stopping {
		return statusStopping
	}
	if run.Recovering {
		return "recovering"
	}
	return label
}

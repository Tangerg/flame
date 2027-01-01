package terminal

import (
	"context"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/term"
)

type runLink interface {
	terminalClosed() bool
	raiseAttention(signal attentionSignal)
}

type runSession interface {
	presentRecorded()
}

type runs struct {
	execution executionState

	runtime     Runs
	workbench   *workbench.Store
	queue       *workbench.Queue
	session     *sessionState
	tasks       taskRunner
	every       func(time.Duration, func()) func()
	setProgress func(term.Progress)
	report      func(workbenchConcern, error)
	link        runLink
	sessions    runSession

	transcript  func() *transcriptView
	status      *statusView
	activity    *activityView
	prompts     *interruptPrompts
	queueEditor *queueEditor
	composer    *promptComposer
}

func (r *runs) observing() bool { return r.session.busy() || r.sending() }

func (r *runs) blocksAdmission() bool { return r.observing() || r.execution.pendingCancel != nil }

func (r *runs) sending() bool {
	return r.tasks.operations.Active(startRunOperation) || r.tasks.operations.Active(answerRunOperation)
}

// stopUnconfirmed reports a stop that the Runtime has not answered, even for a
// prompt that is not a Run yet.
func (r *runs) stopUnconfirmed() bool {
	start, sent := r.queue.PendingStart(r.session.Info.ID)
	return r.execution.pendingCancel != nil || sent && start.Cancellation != nil
}

// stopping reports a Run that a stop is about to end, whoever asked for it.
func (r *runs) stopping() bool {
	current, _ := r.session.currentRun()
	return current.Stopping || r.stopUnconfirmed()
}

// preparingSteer reports a message whose files are being read. Its text is
// still in the composer.
func (r *runs) preparingSteer() bool {
	return r.tasks.operations.Active(inputPreparationOperation) && !r.session.starting
}

func (r *runs) stoppable() bool {
	return !r.session.missing && (r.session.busy() || r.tasks.operations.Active(inputPreparationOperation))
}

// The start receipt is the only cancellation target between queue retirement
// and the first authoritative session observation.
func (r *runs) releaseObservedOpening() {
	opening := r.execution.opening
	if opening == nil {
		return
	}
	if r.session.starting {
		return
	}
	if start, sent := r.queue.PendingStart(r.session.Info.ID); !sent || start.Prompt.ID != opening.Prompt {
		r.execution.opening = nil
	}
}

func (r *runs) stopAnimation() {
	if r.execution.stopAnimation != nil {
		r.execution.stopAnimation()
		r.execution.stopAnimation = nil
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
	pendingStart workbench.PendingStart
}

func (r *runs) settleOpeningForShutdown() error {
	if r.blocksAdmission() || r.execution.opening == nil {
		return nil
	}
	if err := r.settleStart(r.execution.opening.Prompt); err != nil {
		return fmt.Errorf("settle acknowledged run start: %w", err)
	}
	return nil
}

func (r *runs) planShutdown(stageable bool) runShutdown {
	if pending := r.execution.pendingCancel; pending != nil {
		return runShutdown{owes: shutdownCancelsRun, cancellation: *pending}
	}
	if start, sent := r.queue.PendingStart(r.session.Info.ID); stageable && sent && start.Cancellation != nil {
		return runShutdown{owes: shutdownCancelsStart, pendingStart: start}
	}
	return runShutdown{}
}

func (r *runs) finishShutdown(ctx context.Context, plan runShutdown) error {
	switch plan.owes {
	case shutdownCancelsRun:
		if err := r.cancelRuntimeNow(ctx, plan.cancellation); err != nil {
			return unconfirmedStop(err)
		}
		if plan.cancellation.opening != "" {
			return r.retirePrompt(plan.cancellation.opening)
		}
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

func (r *runs) resumeRestored(previous *sessionState) {
	r.status.Reset()
	if err := r.presentRun(previous, time.Time{}); err != nil {
		r.fail(err)
	}
}

func (r *runs) presentRun(previous *sessionState, observed time.Time) error {
	r.session.activeSince = time.Time{}
	active, found := r.session.ActiveRun()
	switch {
	case !found:
		r.settleCurrentRunStatus()
	case active.Status == protocol.RunStatusWaiting:
		r.awaitAnswers()
	default:
		since, err := activeSince(previous, active, observed)
		if err != nil {
			return err
		}
		r.session.activeSince = since
		r.showRunProgress(active)
	}
	r.syncAnimation()
	return nil
}

// Runtime settles active time at segment boundaries. Replacing the view
// within a segment preserves its time base, even when we joined too late
// to know it.
func activeSince(previous *sessionState, run protocol.Run, observed time.Time) (time.Time, error) {
	if previous != nil {
		prior, ok := previous.currentRun()
		if ok && prior.ID == run.ID && prior.Status == protocol.RunStatusRunning && prior.ActiveMS == run.ActiveMS {
			return previous.activeSince, nil
		}
	}
	carried, err := conversation.ActiveDuration(run)
	if err != nil || observed.IsZero() {
		return time.Time{}, err
	}
	return observed.Add(-carried), nil
}

func runActivity(run protocol.Run, label string) string {
	if run.Stopping {
		return statusStopping
	}
	if run.Recovering {
		return "recovering"
	}
	if run.Compaction != nil {
		return "compacting the context"
	}
	return label
}

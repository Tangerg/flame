package terminal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/core/term"
)

const (
	animationInterval = 100 * time.Millisecond
)

type activeDurationClock struct {
	carried          time.Duration
	segmentStartedAt time.Time
}

func (a *activeDurationClock) start(carried time.Duration, at time.Time) {
	a.carried = carried
	a.segmentStartedAt = at
}

func (a *activeDurationClock) elapsed(at time.Time) time.Duration {
	if a.segmentStartedAt.IsZero() {
		return a.carried
	}
	current := at.Sub(a.segmentStartedAt)
	if current < 0 {
		return a.carried
	}
	return a.carried + current
}

type preparedStart struct {
	target      protocol.StartTarget
	attachments []protocol.InputBlock
}

// Capture the destination before any attachment or workspace I/O. Another
// client may have replaced the history by the time the command gets there.
func prepareStart(runtime Runtime, session conversation.Session, prompt authoring.Prompt) func(context.Context) (preparedStart, error) {
	return func(ctx context.Context) (preparedStart, error) {
		var target protocol.StartTarget
		var err error
		if prompt.Opening == nil {
			target, err = session.StartTarget()
		} else {
			target, err = retry.UntilReached(func(ctx context.Context) (protocol.StartTarget, error) {
				return runtime.PrepareStart(ctx, authoring.Destination{Opening: prompt.Opening})
			})(ctx)
		}
		if err != nil {
			return preparedStart{}, err
		}
		attachments, err := runtime.CaptureAttachments(ctx, prompt.Message, retry.Reconnect)
		return preparedStart{target: target, attachments: attachments}, err
	}
}

func (r *runs) startQueuedRun(prompt authoring.Prompt) bool {
	if !r.tasks.sessionFence(inputPreparationOperation,
		prepareStart(r.runtime, r.session.Session(), prompt),
		func(prepared preparedStart, err error) {
			if err == nil {
				err = r.startPreparedRun(prompt.ID, prepared)
			}
			if err != nil {
				r.keepUnsent(prompt.ID, err)
			}
		},
	) {
		return false
	}
	r.transcript().echoPrompt(prompt.Message)
	r.transcript().Follow()
	r.status.beginRun("starting")
	return true
}

func (r *runs) startPreparedRun(prompt authoring.PromptID, prepared preparedStart) error {
	if r.session.busy() {
		return conversation.ErrSessionBusy
	}
	id := r.session.Info.ID
	start, err := r.queue.StageStart(id, prompt, r.runtime.NewCommand(), prepared.target, prepared.attachments)
	if err != nil {
		return err
	}
	r.session.starting = true
	// Runtime active time starts with the Run.
	r.execution.clock = activeDurationClock{}
	r.sendOpening(startRunOperation, streamOpening{
		send: func(ctx context.Context) (runworkflow.Admission, error) {
			return runworkflow.Start(ctx, r.runtime, start)
		},
		accepted: func(admitted runworkflow.Admission) {
			r.execution.opening = &openingReceipt{RunID: admitted.RootRunID, Prompt: prompt}
			if r.closeStart(prompt) && !r.session.busy() {
				// The watch may have already delivered the final outcome.
				r.drainQueue()
			}
		},
		retired: func() error { return r.forgetStart(prompt) },
		rejected: func(failure error) error {
			if errors.Is(failure, mutation.ErrOutcomeUnknown) {
				return failure
			}
			r.keepUnsent(prompt, failure)
			if overtaken(failure) && r.session.Info.Current.Start.Condition != prepared.target.Condition {
				// The competing turn may have finished before this refusal arrived.
				r.drainQueue()
			}
			return nil
		},
	})
	return nil
}

// Either the receipt or the watch can arrive first. A matching Run replaces
// the local echo, but only the receipt retires the prompt in the workbench.
func (r *runs) openingVisible(view conversation.View) bool {
	if receipt := r.execution.opening; receipt != nil {
		_, seen := view.RunByID(receipt.RunID)
		return seen
	}
	start, sent := r.queue.PendingStart(view.Info.ID)
	if !sent {
		return false
	}
	digest := identity.OpeningKeyDigest(string(start.ID))
	return slices.ContainsFunc(view.Items.Runs, func(run protocol.Run) bool {
		return run.OpeningKeyDigest == digest
	})
}

// overtaken reports that another client was faster.
func overtaken(failure error) bool {
	return errors.Is(failure, conversation.ErrSessionBusy) || errors.Is(failure, protocol.ErrConditionStale)
}

// keepUnsent ends an attempt to start a Run without losing its prompt.
func (r *runs) keepUnsent(prompt authoring.PromptID, failure error) {
	id, waits := r.session.Info.ID, overtaken(failure)
	returned, err := false, error(nil)
	if !waits && r.queue.WaitingCount(id) == 0 {
		returned, err = r.returnToComposer(prompt)
	}
	if !returned {
		err = errors.Join(err, r.queue.Requeue(id, prompt))
	}
	r.syncQueue()
	if waits {
		// It goes out after what the other client has started.
		r.execution.queue.called = prompt
	}
	r.withdrawPrompt()
	if err != nil {
		r.fail(fmt.Errorf("keep the unsent prompt: %w", err))
	}
	if waits {
		return
	}
	r.transcript().Append(presentError(r.transcript().theme, "Not sent: "+failure.Error()))
	r.status.fail(false)
	r.link.raiseAttention(failureAttention())
}

// returnToComposer hands a prompt back to its writer, unless the composer holds
// something else by now.
func (r *runs) returnToComposer(prompt authoring.PromptID) (bool, error) {
	if !r.composer.vacant() {
		return false, nil
	}
	var message authoring.Message
	if err := r.composer.commitAuthoring(func() error {
		var err error
		message, err = r.queue.ReturnToDraft(r.session.Info.ID, prompt)
		return err
	}); err != nil {
		return false, err
	}
	r.composer.replaceDraft(message)
	return true, nil
}

// withdrawPrompt takes a prompt that did not become a Run off the page.
func (r *runs) withdrawPrompt() {
	r.session.starting = false
	if r.transcript().echoed {
		r.sessions.presentRecorded()
		r.status.Reset()
		r.resumeRestored()
	}
	r.syncAnimation()
}

// forgetStart drops a prompt whose Run has been removed since.
func (r *runs) forgetStart(prompt authoring.PromptID) error {
	if err := r.retirePrompt(prompt); err != nil {
		return err
	}
	r.withdrawPrompt()
	return nil
}

// streamOpening is a command that a Run goes on from.
type streamOpening struct {
	send     func(context.Context) (runworkflow.Admission, error)
	accepted func(runworkflow.Admission)
	// retired takes a Run that has been removed since.
	retired  func() error
	rejected func(error) error
}

func (r *runs) sendOpening(slot operationSlot, opening streamOpening) {
	if !r.tasks.session(slot, opening.send, func(admitted runworkflow.Admission, err error) {
		switch {
		case err != nil:
			r.fail(opening.rejected(err))
		case admitted.Retired:
			r.fail(opening.retired())
		default:
			opening.accepted(admitted)
		}
	}) {
		r.fail(opening.rejected(slot.busy()))
	}
	r.syncAnimation()
}

func (r *runs) showRunProgress(active protocol.Run) {
	if r.stopping() {
		r.status.active(statusStopping)
		return
	}
	r.status.active(runActivity(active, r.transcript().liveActivity()))
}

func (r *runs) settleObservedRun() {
	r.link.refreshOpenTimeline()
	if r.session.busy() || r.session.outcome().Kind == "" || r.steering.undecided() {
		return
	}
	if pending := r.execution.pendingCancel; pending != nil && pending.request.RunID == r.session.runID() {
		r.releaseCancellation(pending)
	}
	if !r.queue.Sending(r.session.Info.ID) {
		r.execution.opening = nil
		if r.drainQueue() {
			return
		}
	}
	r.link.raiseAttention(outcomeAttention(r.session.outcome()))
}

func outcomeNotification(outcome conversation.Outcome) string {
	switch outcome.Kind {
	case runoutcome.Completed:
		return "flame run completed"
	case runoutcome.Canceled:
		return "flame run canceled"
	case runoutcome.TimedOut:
		return "flame run " + conversation.Ending(outcome.Kind)
	case runoutcome.Failed, runoutcome.Lost:
		return "flame run failed"
	default:
		return ""
	}
}

func (r *runs) fail(err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	r.prompts.dismiss()
	if r.execution.opening == nil {
		r.session.starting = false
	}
	r.transcript().rejectLivePresentation()
	r.transcript().Append(presentError(r.transcript().theme, err.Error()))
	blocked := r.runAdmissionBlocked()
	r.status.fail(blocked)
	r.syncAnimation()
	r.link.raiseAttention(failureAttention())
}

func (r *runs) syncAnimation() {
	running := r.session.running()
	switch {
	case running && r.execution.stopClock == nil:
		r.execution.stopClock = r.every(animationInterval, func() {
			r.status.tick(r.execution.clock.elapsed(time.Now()))
		})
	case !running && r.execution.stopClock != nil:
		r.execution.stopClock()
		r.execution.stopClock = nil
	}
	state := term.Progress{}
	if running {
		state.State = term.ProgressIndeterminate
	}
	r.setProgress(state)
}

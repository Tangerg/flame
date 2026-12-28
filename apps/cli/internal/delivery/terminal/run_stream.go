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

// Runtime settles active time at segment boundaries. A snapshot can tell us
// that a segment is running, but not how long it ran before we attached.
func (r *runs) observeSegment(previous *sessionState, at time.Time) (protocol.Run, error) {
	active, _ := r.session.ActiveRun()
	duration, err := conversation.ActiveDuration(active)
	if err != nil {
		return protocol.Run{}, err
	}
	if previous == nil || !previous.running() || previous.runID() != active.ID || r.execution.clock.carried != duration {
		r.execution.clock = activeDurationClock{carried: duration, segmentStartedAt: at}
		r.status.elapsed = ""
	}
	return active, nil
}

func (a *activeDurationClock) elapsed(at time.Time) time.Duration {
	if a.segmentStartedAt.IsZero() {
		return 0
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
		var attachments []protocol.InputBlock
		if prompt.NeedsUpload() {
			attachments, err = runtime.CaptureAttachments(ctx, prompt.Message, retry.Reconnect)
		}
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
	r.session.starting = true
	r.transcript().echoPrompt(prompt.Message)
	r.transcript().Follow()
	r.status.beginRun("starting")
	return true
}

func (r *runs) startPreparedRun(prompt authoring.PromptID, prepared preparedStart) error {
	id := r.session.Info.ID
	start, err := r.queue.StageStart(id, prompt, r.runtime.NewCommand(), prepared.target, prepared.attachments)
	if err != nil {
		return err
	}
	// Runtime active time starts with the Run.
	r.execution.clock = activeDurationClock{}
	if !r.tasks.session(startRunOperation, func(ctx context.Context) (runworkflow.Admission, error) {
		return runworkflow.Start(ctx, r.runtime, start)
	}, func(admitted runworkflow.Admission, err error) {
		switch {
		case errors.Is(err, mutation.ErrOutcomeUnknown):
			r.fail(err)
		case err != nil:
			r.keepUnsent(prompt, err)
			if overtaken(err) && r.session.Info.Current.Start.Condition != prepared.target.Condition {
				// The competing turn may have finished before this refusal arrived.
				r.drainQueue()
			}
		case admitted.Retired:
			r.fail(r.forgetStart(prompt))
		default:
			r.execution.opening = &openingReceipt{RunID: admitted.RootRunID, Prompt: prompt}
			if r.closeStart(prompt) && !r.session.busy() {
				// The watch may have already delivered the final outcome.
				r.drainQueue()
			}
		}
	}) {
		return startRunOperation.busy()
	}
	r.syncAnimation()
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
	if r.session.starting {
		r.session.starting = false
		r.sessions.presentRecorded()
		r.status.Reset()
		r.resumeRestored(nil)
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

func (r *runs) showRunProgress(active protocol.Run) {
	if r.stopping() {
		r.status.active(statusStopping)
		return
	}
	r.status.active(runActivity(active, r.transcript().liveActivity()))
}

func (r *runs) settleObservedRun() {
	r.link.refreshOpenTimeline()
	if r.session.busy() || r.session.outcome().Kind == "" {
		return
	}
	if r.workbench.HasSteers(r.session.Info.ID) {
		return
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

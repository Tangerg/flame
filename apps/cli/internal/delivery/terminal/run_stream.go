package terminal

import (
	"context"
	"errors"
	"fmt"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/core/term"
)

const (
	animationInterval = 100 * time.Millisecond
)

var errStreamFollowerUnavailable = errors.New("stream follower ownership is unavailable")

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

// prepareStart waits for the Runtime, so a prompt written while it is away goes
// out when it is back.
func prepareStart(runtime Runtime, sessionID string, prompt authoring.Prompt) func(context.Context) (preparedStart, error) {
	to := authoring.Destination{SessionID: sessionID}
	if prompt.Opening != nil {
		to = authoring.Destination{Opening: prompt.Opening}
	}
	return func(ctx context.Context) (preparedStart, error) {
		target, err := retry.UntilReached(func(ctx context.Context) (protocol.StartTarget, error) {
			return runtime.PrepareStart(ctx, to)
		})(ctx)
		if err != nil {
			return preparedStart{}, err
		}
		attachments, err := retry.UntilReached(func(ctx context.Context) ([]protocol.InputBlock, error) {
			return runtime.CaptureAttachments(ctx, prompt.Message)
		})(ctx)
		return preparedStart{target: target, attachments: attachments}, err
	}
}

func (r *runs) startQueuedRun(prompt authoring.Prompt) bool {
	if !r.tasks.sessionFence(inputPreparationOperation,
		prepareStart(r.runtime, r.session.current.ID, prompt),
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
	r.sessions.supersedeSessionRefresh()
	r.transcript().echoPrompt(prompt.Message)
	r.transcript().Follow()
	r.status.beginRun("starting")
	return true
}

func (r *runs) startPreparedRun(prompt authoring.PromptID, prepared preparedStart) error {
	if err := r.execution.conversation.Starting(); err != nil {
		return errors.Join(conversation.ErrSessionBusy, err)
	}
	id := r.session.current.ID
	start, err := r.queue.StageStart(id, prompt, r.runtime.NewCommand(), prepared.target, prepared.attachments)
	if err != nil {
		return err
	}
	// Runtime active time starts with the Run.
	r.execution.clock = activeDurationClock{}
	r.followOpening(id, streamOpening{
		send: func(ctx context.Context) (runworkflow.Admission, error) {
			return runworkflow.Start(ctx, r.runtime, start)
		},
		accepted: func(admitted runworkflow.Admission) {
			r.execution.opening = &openingReceipt{RunID: admitted.RootRunID, Prompt: prompt}
			r.closeStart(prompt)
		},
		retired: func() error { return r.forgetStart(prompt) },
		rejected: func(failure error) error {
			if errors.Is(failure, mutation.ErrOutcomeUnknown) {
				return failure
			}
			r.keepUnsent(prompt, failure)
			return nil
		},
	})
	return nil
}

// overtaken reports that another client was faster.
func overtaken(failure error) bool {
	return errors.Is(failure, conversation.ErrSessionBusy) || errors.Is(failure, protocol.ErrConditionStale)
}

// keepUnsent ends an attempt to start a Run without losing its prompt.
func (r *runs) keepUnsent(prompt authoring.PromptID, failure error) {
	id, waits := r.session.current.ID, overtaken(failure)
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
		r.session.invalidate()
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
		message, err = r.queue.ReturnToDraft(r.session.current.ID, prompt)
		return err
	}); err != nil {
		return false, err
	}
	r.composer.replaceDraft(message)
	return true, nil
}

// withdrawPrompt takes a prompt that did not become a Run off the page.
func (r *runs) withdrawPrompt() {
	if r.starting() {
		if err := r.execution.conversation.StopStarting(); err != nil {
			r.fail(err)
			return
		}
	}
	if r.transcript().echoed {
		r.sessions.presentRecorded()
		r.status.Reset()
		r.settleCurrentRunStatus()
	}
	r.syncAnimation()
	// A change that came in the meantime waited for the Run.
	if r.session.freshness == sessionStale {
		r.sessions.refreshInvalidatedSession(refreshAfterChange)
	}
}

// forgetStart drops a prompt whose Run has been removed since.
func (r *runs) forgetStart(prompt authoring.PromptID) error {
	if err := r.retirePrompt(prompt); err != nil {
		return err
	}
	r.session.invalidate()
	r.withdrawPrompt()
	return nil
}

func (r *runs) starting() bool {
	current := r.execution.conversation
	return current.Phase() == conversation.Running && current.RunID() == ""
}

// streamOpening is a command that a Run goes on from.
type streamOpening struct {
	send     func(context.Context) (runworkflow.Admission, error)
	accepted func(runworkflow.Admission)
	// retired takes a Run that has been removed since.
	retired  func() error
	rejected func(error) error
}

func (r *runs) followOpening(sessionID string, opening streamOpening) {
	r.startFollowing(func(ctx context.Context, lease *operationLease) {
		streamFollower{runs: r, ctx: ctx, lease: lease, sessionID: sessionID}.open(opening)
	})
}

func (r *runs) showRunProgress(active conversation.Run) {
	if r.stopping() {
		r.status.active(statusStopping)
		return
	}
	r.status.active(runActivity(active, r.transcript().liveActivity()))
}

func (r *runs) settleObservedRun() {
	r.link.refreshOpenTimeline()
	if r.session.freshness == sessionStale {
		r.sessions.refreshInvalidatedSession(refreshSettlingRun)
		return
	}
	if r.execution.conversation.Phase() != conversation.Idle || r.execution.conversation.Outcome().Kind == "" || r.steering.undecided() {
		return
	}
	if pending := r.execution.pendingCancel; pending != nil && pending.request.RunID == r.conversation().RunID() {
		r.releaseCancellation(pending)
	}
	if !r.queue.Sending(r.session.current.ID) {
		r.execution.opening = nil
		if r.drainQueue() {
			return
		}
	}
	r.link.raiseAttention(outcomeAttention(r.execution.conversation.Outcome()))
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
	if r.starting() && r.execution.opening == nil {
		err = errors.Join(err, r.execution.conversation.StopStarting())
	}
	r.transcript().rejectLivePresentation()
	r.transcript().Append(presentError(r.transcript().theme, err.Error()))
	blocked := r.runAdmissionBlocked()
	r.status.fail(blocked)
	r.syncAnimation()
	r.link.raiseAttention(failureAttention())
}

func (r *runs) dropStream() {
	r.tasks.operations.Cancel(streamOperation)
}

func (r *runs) startFollowing(work func(context.Context, *operationLease)) {
	r.sessions.supersedeSessionRefresh()
	if r.tasks.operations.GoSession(streamOperation, work) {
		r.syncAnimation()
		return
	}
	r.fail(errStreamFollowerUnavailable)
}

func (r *runs) syncAnimation() {
	running := r.execution.conversation.Phase() == conversation.Running && r.following()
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

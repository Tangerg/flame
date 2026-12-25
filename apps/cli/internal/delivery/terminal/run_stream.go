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

func preparePromptInput(runtime Runtime, store *workbench.Store, message authoring.Message) func(context.Context) (*workbench.PreparedAttachments, error) {
	return func(ctx context.Context) (*workbench.PreparedAttachments, error) {
		attachments, err := runtime.CaptureAttachments(ctx, message)
		if err != nil {
			return nil, err
		}
		return store.PrepareAttachments(ctx, message, attachments)
	}
}

type preparedStart struct {
	target      protocol.StartTarget
	attachments *workbench.PreparedAttachments
}

// prepareStart waits for the Runtime, so a prompt written while it is away goes
// out when it is back.
func prepareStart(runtime Runtime, store *workbench.Store, draft authoring.RunDraft) func(context.Context) (preparedStart, error) {
	return func(ctx context.Context) (preparedStart, error) {
		target, err := retry.UntilReached(func(ctx context.Context) (protocol.StartTarget, error) {
			return runtime.PrepareStart(ctx, draft.RunStartParameters)
		})(ctx)
		if err != nil {
			return preparedStart{}, err
		}
		attachments, err := retry.UntilReached(preparePromptInput(runtime, store, draft.Message))(ctx)
		return preparedStart{target: target, attachments: attachments}, err
	}
}

func (r *runs) startQueuedRun(pending workbench.PendingRun) bool {
	if !r.tasks.sessionFence(inputPreparationOperation,
		prepareStart(r.runtime, r.workbench, pending.Command),
		func(prepared preparedStart, err error) {
			if err == nil {
				err = r.startPreparedRun(pending.Command, prepared)
			}
			if err != nil {
				r.keepUnsent(pending, err)
			}
		},
	) {
		return false
	}
	r.sessions.supersedeSessionRefresh()
	r.transcript().echoPrompt(pending.Command.Message)
	r.transcript().Follow()
	r.status.beginRun("starting")
	return true
}

func (r *runs) startPreparedRun(command authoring.RunDraft, prepared preparedStart) error {
	if err := r.execution.conversation.Starting(); err != nil {
		return errors.Join(conversation.ErrSessionBusy, err)
	}
	replay, err := r.replayPolicy.NewGuard()
	if err != nil {
		return err
	}
	pending, err := r.queue.PrepareDispatch(command.SessionID, command.CommandID, prepared.target, replay, prepared.attachments)
	if err != nil {
		return err
	}
	// Runtime active time starts with the Run.
	r.execution.clock = activeDurationClock{}
	r.followOpening(command.SessionID, func(ctx context.Context) (runworkflow.Opening, error) {
		return runworkflow.OpenPendingStart(ctx, r.runtime, r.workbench, pending, r.replayPolicy)
	}, streamOpeningObserver{
		accepted: func(opened runworkflow.Opening) streamOpeningDisposition {
			r.execution.opening = &openingReceipt{SessionID: command.SessionID, RunID: opened.RootRunID, CommandID: command.CommandID}
			r.settleQueuedDispatch(command.SessionID, command.CommandID)
			return followOpenedStream
		},
		rejected: func(failure error) error {
			switch {
			case errors.Is(failure, conversation.ErrOpeningRetired):
				return r.forgetStart(command)
			case mutation.OutcomeUnknown(failure):
				return failure
			}
			r.keepUnsent(pending, failure)
			return nil
		},
	})
	return nil
}

// keepUnsent ends an attempt to start a Run without losing its prompt.
func (r *runs) keepUnsent(pending workbench.PendingRun, failure error) {
	command := pending.Command
	// Another client was faster. The prompt waits for what that one has started.
	overtaken := errors.Is(failure, conversation.ErrSessionBusy) || errors.Is(failure, protocol.ErrConditionStale)
	returned, err := false, error(nil)
	if !overtaken && r.queue.WaitingCount(command.SessionID) == 0 {
		returned, err = r.returnToComposer(command)
	}
	switch {
	case returned:
	case pending.Dispatch != nil:
		err = errors.Join(err, r.queue.RequeueDispatch(command.SessionID, command.CommandID))
	default:
		r.queue.ReleasePreparation(command.SessionID)
	}
	r.syncQueue()
	if overtaken {
		r.execution.queue.called = authoring.QueueEntryID(command.CommandID)
		r.session.invalidate()
	}
	r.withdrawPrompt()
	if err != nil {
		r.fail(fmt.Errorf("keep the unsent prompt: %w", err))
	}
	if overtaken {
		return
	}
	r.transcript().Append(presentError(r.transcript().theme, "Not sent: "+failure.Error()))
	r.status.fail(false)
	r.link.raiseAttention(failureAttention())
}

// returnToComposer hands a prompt back to its writer, unless the composer holds
// something else by now.
func (r *runs) returnToComposer(command authoring.RunDraft) (bool, error) {
	if !r.composer.vacant() {
		return false, nil
	}
	var message authoring.Message
	if err := r.composer.commitAuthoring(func() error {
		var err error
		message, err = r.queue.ReturnToDraft(command.SessionID, command.CommandID)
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
func (r *runs) forgetStart(command authoring.RunDraft) error {
	if err := r.retireQueuedCommand(command.SessionID, command.CommandID); err != nil {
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

type streamOpeningDisposition uint8

const (
	rejectOpenedStream streamOpeningDisposition = iota
	followOpenedStream
)

type streamOpeningObserver struct {
	accepted func(runworkflow.Opening) streamOpeningDisposition
	rejected func(error) error
}

func (r *runs) followOpening(
	sessionID string,
	open func(context.Context) (runworkflow.Opening, error),
	observer streamOpeningObserver,
) {
	r.startFollowing(func(ctx context.Context, lease *operationLease) {
		follower := streamFollower{
			runs: r, ctx: ctx, lease: lease, sessionID: sessionID,
			open: open,
		}
		follower.opening = observer
		follower.run()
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
	if _, dispatching := r.queue.Dispatching(r.session.current.ID); !dispatching {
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

package terminal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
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

type startRunCallError struct{ err error }

func (s *startRunCallError) Error() string { return s.err.Error() }
func (s *startRunCallError) Unwrap() error { return s.err }

type resumeRunCallError struct{ err error }

func (r *resumeRunCallError) Error() string { return r.err.Error() }
func (r *resumeRunCallError) Unwrap() error { return r.err }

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

func prepareStart(runtime Runtime, store *workbench.Store, draft authoring.RunDraft) func(context.Context) (preparedStart, error) {
	return func(ctx context.Context) (preparedStart, error) {
		target, err := runtime.PrepareStart(ctx, draft.RunStartParameters)
		if err != nil {
			return preparedStart{}, err
		}
		attachments, err := preparePromptInput(runtime, store, draft.Message)(ctx)
		return preparedStart{target: target, attachments: attachments}, err
	}
}

func (r *runs) startQueuedRun(pending workbench.PendingRun, status string) bool {
	if pending.Dispatch != nil {
		return r.startPreparedRun(pending, preparedStart{}, status)
	}
	started := r.tasks.sessionFence(inputPreparationOperation,
		prepareStart(r.runtime, r.workbench, pending.Command),
		func(prepared preparedStart, err error) {
			if err == nil && r.startPreparedRun(pending, prepared, status) {
				return
			}
			r.queue.ReleasePreparation(pending.Command.SessionID)
			r.syncQueue()
			r.prompt.SetBusy(r.runAdmissionBlocked())
			if err != nil {
				r.link.message("run start blocked: prepare input: " + err.Error())
			}
		},
	)
	if started {
		r.prompt.SetBusy(true)
		r.status.note("preparing input")
	}
	return started
}

func (r *runs) startPreparedRun(pending workbench.PendingRun, prepared preparedStart, status string) bool {
	if err := r.execution.conversation.Starting(); err != nil {
		r.fail(err)
		return false
	}
	if pending.Dispatch == nil {
		replay, err := r.replayPolicy.NewGuard()
		if err != nil {
			r.fail(errors.Join(err, r.execution.conversation.StopStarting()))
			return false
		}
		command := pending.Command
		pending, err = r.queue.PrepareDispatch(command.SessionID, command.CommandID, prepared.target, replay, prepared.attachments)
		if err != nil {
			r.link.message("run start blocked: save dispatching run: " + err.Error())
			if rollbackErr := r.execution.conversation.StopStarting(); rollbackErr != nil {
				r.fail(errors.Join(err, rollbackErr))
			}
			return false
		}
	}
	input := pending.Command.RunStartParameters

	r.presentRunStart(status)
	r.followOpening(input.SessionID, func(ctx context.Context) (runworkflow.Opening, error) {
		opened, err := runworkflow.OpenPendingStart(ctx, r.runtime, r.workbench, pending, r.replayPolicy)
		if err != nil {
			return runworkflow.Opening{}, &startRunCallError{err: err}
		}
		return opened, nil
	}, streamOpeningObserver{
		accepted: func(opened runworkflow.Opening) streamOpeningDisposition {
			r.acceptStartedRun(input, opened.RootRunID)
			return followOpenedStream
		},
		rejected: func(err error) error {
			if errors.Is(err, conversation.ErrOpeningRetired) {
				return errors.Join(err, r.retireQueuedCommand(input.SessionID, input.CommandID))
			}
			if mutation.OutcomeUnknown(err) {
				r.report(workbenchRunOutbox, pendingInputIssue(input.CommandID, err))
				return err
			}
			return errors.Join(err, r.requeueDefinitivelyRefusedStart(input, err))
		},
	})
	return true
}

func (r *runs) presentRunStart(status string) {
	r.transcript().Follow()
	r.activity.Reset()
	r.prompt.SetBusy(true)
	r.status.beginRun(status)
	r.execution.clock.start(0, time.Now())
}

func (r *runs) acceptStartedRun(input authoring.RunStartParameters, runID string) {
	r.execution.opening = &openingReceipt{SessionID: input.SessionID, RunID: runID, CommandID: input.CommandID}
	pending, found := r.queue.Head(input.SessionID)
	if !found || pending.Command.CommandID != input.CommandID {
		return
	}
	cancellation := pending.Cancellation()
	if cancellation == nil {
		r.settleQueuedDispatch(input.SessionID, input.CommandID)
		return
	}
	r.status.active(statusCanceling)
	r.cancelRuntime(conversation.CancelRun{SessionKey: r.session.current.Key(),
		CommandID: cancellation.CommandID,
		RunID:     runID,
		Reason:    unconfirmedStartCancellationReason,
	})
}

func (r *runs) requeueDefinitivelyRefusedStart(input authoring.RunStartParameters, failure error) error {
	_, refused := errors.AsType[*startRunCallError](failure)
	_, dispatchingPresent := r.queue.Dispatching(input.SessionID)
	if !refused || !dispatchingPresent {
		return nil
	}
	if err := r.queue.RequeueDispatch(input.SessionID, input.CommandID); err != nil {
		return fmt.Errorf("requeue refused run: %w", err)
	}
	return nil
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

func (r *runs) noteBlockStarted(runID string, block conversation.Block) {
	if r.cancelPending() || r.queuedDispatchCanceling() {
		return
	}
	var label string
	switch block.Kind {
	case conversation.BlockReasoning:
		label = "thinking"
	case conversation.BlockAssistant:
		label = "writing"
	case conversation.BlockTool:
		if block.Tool == nil {
			return
		}
		label = strings.TrimSpace(block.Tool.Summary)
		if label == "" {
			label = "using " + toolLabel(*block.Tool)
		}
	default:
		return
	}
	if runID != r.execution.conversation.RunID() {
		label = "subagent · " + label
	}
	r.status.active(label)
}

func (r *runs) settleObservedRun() {
	r.link.refreshOpenTimeline()
	if r.session.freshness == sessionStale {
		r.sessions.refreshInvalidatedSession(refreshSettlingRun)
		return
	}
	if r.execution.conversation.Phase() != conversation.Idle || r.execution.conversation.Outcome().Status == "" {
		return
	}
	r.settleCurrentRunStatus()
	r.prompt.SetBusy(false)
	_, dispatching := r.queue.Dispatching(r.session.current.ID)
	if !dispatching {
		r.execution.opening = nil
	} else if r.queuedDispatchCanceling() || r.execution.pendingCancel != nil {
		r.status.note(statusCanceling)
	} else if r.tasks.operations.Active(pendingRunSettlementOperation) {
		r.status.note("run complete · retrying local settlement")
	} else {
		r.status.note("pending prompt outcome unknown")
	}
	if !dispatching && r.drainQueue() {
		return
	}
	r.steering.refreshSteerPresentation()
	r.link.raiseAttention(outcomeAttention(r.execution.conversation.Outcome()))
}

func outcomeNotification(outcome conversation.Outcome) string {
	switch outcome.Status {
	case runoutcome.Completed:
		return "flame run completed"
	case runoutcome.Canceled:
		return "flame run canceled"
	case runoutcome.TimedOut:
		return "flame run stopped: " + string(outcome.Status)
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
	if r.execution.conversation.Phase() == conversation.Running &&
		r.execution.conversation.RunID() == "" && r.execution.opening == nil {
		err = errors.Join(err, r.execution.conversation.StopStarting())
	}
	r.transcript().rejectLivePresentation()
	r.transcript().Append(presentError(r.transcript().theme, err.Error()))
	blocked := r.runAdmissionBlocked()
	r.prompt.SetBusy(blocked)
	r.status.fail(err.Error(), blocked)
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

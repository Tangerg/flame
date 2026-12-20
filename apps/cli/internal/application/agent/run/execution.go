package run

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

// ErrViewDetached ends observation while leaving the Runtime-owned Run available to other clients.
var ErrViewDetached = errors.New("run observer detached")

const cancellationTimeout = 5 * time.Second

type Renderer interface {
	Begin(conversation.Run, authoring.RunOptions) error
	Render(conversation.RunEvent) error
	Reconcile(conversation.SessionSnapshot) error
	Close() error
}

type SessionReader interface {
	GetSession(context.Context, string) (conversation.SessionSnapshot, error)
	ReadSessionTranscript(context.Context, string) (conversation.SessionSnapshot, error)
}

type RunReader interface {
	GetRun(context.Context, protocol.GetRunRequest) (*protocol.RunDetail, error)
}

func PrepareCancellation(ctx context.Context, reader RunReader, target conversation.CancelRun) (conversation.CancelRun, error) {
	detail, err := reader.GetRun(ctx, protocol.GetRunRequest{SessionKey: target.SessionKey, RunID: target.RunID})
	if err != nil {
		return conversation.CancelRun{}, err
	}
	action := detail.Run.Actions.Cancel
	if !action.Allowed || action.Condition == nil {
		if detail.Run.Status == protocol.RunStatusFinished {
			return conversation.CancelRun{}, conversation.ErrRunFinished
		}
		return conversation.CancelRun{}, fmt.Errorf("run cannot be canceled: %s", action.Reason)
	}
	target.Condition = action.Condition.Token
	return target, nil
}

type Lifecycle interface {
	RunReader
	OpeningSource
	SubscribeRun(context.Context, conversation.SubscribeRun) (conversation.SegmentStream, error)
	CancelRun(context.Context, conversation.CancelRun) (protocol.Cancellation, error)
}

type Runtime interface {
	Lifecycle
	SessionReader
}

type Invocation struct {
	Runtime          Runtime
	Renderer         Renderer
	Start            authoring.StartRun
	AnswerInterrupts func(context.Context, []conversation.Interrupt) ([]conversation.InterruptAnswer, error)

	ReplayPolicy mutation.ReplayPolicy
}

func Execute(ctx context.Context, invocation Invocation) (runErr error) {
	if invocation.Runtime == nil {
		return errors.New("run execution requires a runtime")
	}
	if invocation.Renderer == nil {
		return errors.New("run execution requires a renderer")
	}
	if invocation.AnswerInterrupts == nil {
		return errors.New("run execution requires an interrupt handler")
	}
	if invocation.Start.CommandID == "" {
		invocation.Start.CommandID = mutation.NewCommandID()
	}
	if err := invocation.Start.Validate(); err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, invocation.Renderer.Close()) }()
	invocation.Start = invocation.Start.Clone()

	startReplay, err := invocation.ReplayPolicy.NewGuard()
	if err != nil {
		return fmt.Errorf("prepare run start replay guard: %w", err)
	}
	if err := context.Cause(ctx); err != nil {
		return err
	}
	observationCtx, releaseObservation := context.WithCancelCause(context.WithoutCancel(ctx))
	defer releaseObservation(nil)
	// Keep an admitted opening and its stream readable during cancellation so the
	// original Run can be identified and its final events delivered.
	stopDrain := context.AfterFunc(ctx, func() {
		if errors.Is(context.Cause(ctx), ErrViewDetached) {
			releaseObservation(ErrViewDetached)
			return
		}
		timer := time.NewTimer(cancellationTimeout)
		defer timer.Stop()
		select {
		case <-timer.C:
			releaseObservation(context.Cause(ctx))
		case <-observationCtx.Done():
		}
	})
	defer stopDrain()
	var startAttempted bool
	opened, err := openStartCommand(observationCtx, invocation.Runtime, invocation.Start.RunStartParameters, startReplay, invocation.ReplayPolicy,
		func(dispatch context.Context) (conversation.SegmentStream, error) {
			if cause := context.Cause(ctx); cause != nil {
				return conversation.SegmentStream{}, cause
			}
			startAttempted = true
			return invocation.Runtime.StartRun(dispatch, invocation.Start)
		})

	if err != nil {
		if startAttempted && ctx.Err() != nil && !errors.Is(context.Cause(ctx), ErrViewDetached) && mutation.OutcomeUnknown(err) {
			return &CancellationError{cause: fmt.Errorf("confirm opening before cancellation: %w", err)}
		}
		return err
	}
	watcher := watchCancellation(ctx, invocation.Runtime, invocation.Start.SessionID, opened.RunID(), invocation.ReplayPolicy)
	defer func() { runErr = errors.Join(runErr, watcher.Finish()) }()
	run := conversation.Run{ID: opened.RunID(), SessionID: invocation.Start.SessionID, Lineage: conversation.RootRunLineage()}
	if beginErr := invocation.Renderer.Begin(run, invocation.Start.Options); beginErr != nil {
		return beginErr
	}

	driver := executionDriver{
		invocation: invocation, conversation: conversation.New(), current: opened.segment,
	}
	return driver.run(observationCtx, ctx)
}

type cancellationWatcher struct {
	exit   chan struct{}
	result chan error
}

func watchCancellation(
	ctx context.Context,
	runtime Runtime,
	sessionID, runID string,
	replayPolicy mutation.ReplayPolicy,
) *cancellationWatcher {
	watcher := &cancellationWatcher{exit: make(chan struct{}), result: make(chan error, 1)}
	go func() {
		select {
		case <-watcher.exit:
		case <-ctx.Done():
		}
		if ctx.Err() == nil || errors.Is(context.Cause(ctx), ErrViewDetached) {
			watcher.result <- nil
			return
		}
		if err := cancelRequestedRun(ctx, runtime, sessionID, runID, replayPolicy); err != nil {
			watcher.result <- &CancellationError{cause: err}
			return
		}
		watcher.result <- nil
	}()
	return watcher
}

func (c *cancellationWatcher) Finish() error {
	close(c.exit)
	return <-c.result
}

type CancellationError struct{ cause error }

func (c *CancellationError) Error() string { return c.cause.Error() }

func (c *CancellationError) Unwrap() error { return c.cause }

func cancelRequestedRun(
	ctx context.Context,
	runtime Runtime,
	sessionID, runID string,
	replayPolicy mutation.ReplayPolicy,
) error {
	commandID := mutation.NewCommandID()
	cancelCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cancellationTimeout)
	defer cancel()
	replayGuard, err := replayPolicy.NewGuard()
	if err != nil {
		return fmt.Errorf("prepare requested run cancellation replay guard: %w", err)
	}
	snapshot, err := runtime.GetSession(cancelCtx, sessionID)
	if err != nil {
		return err
	}
	target, err := PrepareCancellation(cancelCtx, runtime, conversation.CancelRun{
		CommandID: commandID, SessionKey: snapshot.Session.Key(), RunID: runID, Reason: "CLI execution canceled",
	})
	if errors.Is(err, conversation.ErrRunFinished) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = mutation.Submit(
		cancelCtx, replayPolicy, replayGuard,
		func(ctx context.Context) (protocol.Cancellation, error) { return runtime.CancelRun(ctx, target) },
	)
	if errors.Is(err, conversation.ErrRunFinished) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cancel requested run %s: %w", runID, err)
	}
	return nil
}

type executionDriver struct {
	invocation   Invocation
	conversation *conversation.Conversation
	current      conversation.SegmentStream
	failures     int
}

func (e *executionDriver) run(ctx, turn context.Context) error {
	for {
		if e.current.Events == nil {
			continued, err := e.recover(ctx, turn)
			if !continued {
				return err
			}
			continue
		}
		followed := consume(e.current.Events, e.conversation, e.invocation.Renderer)
		if followed.err == nil && e.conversation.RunID() == e.current.RunID {
			switch e.conversation.Phase() {
			case conversation.Idle:
				return errorForOutcome(e.conversation.Outcome())
			case conversation.Waiting:
				if err := e.resume(ctx, turn, e.conversation.Interrupts(), e.current.RunID); err != nil {
					return err
				}
				continue
			case conversation.Running:
			}
		}
		cause := followed.err
		if cause == nil {
			cause = fmt.Errorf("%w: segment stream ended without a terminal event", conversation.ErrDisconnected)
		}
		if followed.applied > 0 {
			e.failures = 0
		}
		continued, err := e.reconnect(ctx, turn, cause)
		if !continued {
			return err
		}
	}
}

func (e *executionDriver) resume(observation, turn context.Context, interrupts []conversation.Interrupt, runID string) error {
	if err := context.Cause(turn); err != nil {
		return err
	}
	answers, err := e.invocation.AnswerInterrupts(turn, interrupts)
	if err != nil {
		return err
	}
	if err := context.Cause(turn); err != nil {
		return err
	}
	commandID := mutation.NewCommandID()
	command := conversation.ResumeRun{CommandID: commandID, RunID: runID, Answers: answers}
	replayGuard, err := e.invocation.ReplayPolicy.NewGuard()
	if err != nil {
		return fmt.Errorf("prepare run resume replay guard: %w", err)
	}
	continued, err := openResumeCommand(observation, e.invocation.Runtime, commandID, runID, replayGuard, e.invocation.ReplayPolicy,
		func(dispatch context.Context) (conversation.SegmentStream, error) {
			if err := context.Cause(turn); err != nil {
				return conversation.SegmentStream{}, err
			}
			return e.invocation.Runtime.ResumeRun(dispatch, command)
		})

	if err != nil {
		return err
	}
	e.current = continued.segment
	e.failures = 0
	return nil
}

func (e *executionDriver) reconnect(ctx, turn context.Context, cause error) (bool, error) {
	for {
		if RecoveryRequired(cause) {
			return e.recover(ctx, turn)
		}
		e.failures++
		if err := e.waitBeforeReconnect(ctx, cause); err != nil {
			return false, err
		}
		rebound, err := e.invocation.Runtime.SubscribeRun(ctx, conversation.SubscribeRun{
			RunID: e.current.RunID, SegmentID: e.current.SegmentID, AfterEventID: e.conversation.Checkpoint(),
		})
		if err != nil {
			cause = err
			continue
		}
		if err := rebound.ValidateSubscription(); err != nil {
			return false, fmt.Errorf("subscribe run: %w", err)
		}
		e.current = rebound
		return true, nil
	}
}

func (e *executionDriver) recover(ctx, turn context.Context) (bool, error) {
	for {
		recovered, err := RecoverSegment(ctx, e.invocation.Runtime, e.invocation.Start.SessionID, e.current.RunID)
		if err == nil {
			return e.installRecovery(ctx, turn, recovered)
		}
		e.failures++
		if err := e.waitBeforeRecovery(ctx, err); err != nil {
			return false, err
		}
	}
}

// A cause the reconnect policy does not retry is returned unchanged.
func (e *executionDriver) waitBeforeReconnect(ctx context.Context, cause error) error {
	delay, shouldRetry, err := retry.ReconnectDelay(e.failures, cause)
	if err != nil {
		return err
	}
	if !shouldRetry {
		return cause
	}
	return retry.Wait(ctx, delay)
}

func (e *executionDriver) waitBeforeRecovery(ctx context.Context, cause error) error {
	if RecoveryRequired(cause) {
		return mutation.AcknowledgementBackoff().Wait(ctx, e.failures)
	}
	return e.waitBeforeReconnect(ctx, cause)
}

func (e *executionDriver) installRecovery(ctx, turn context.Context, recovered Recovery) (bool, error) {
	if err := e.invocation.Renderer.Reconcile(recovered.Snapshot); err != nil {
		return false, err
	}
	if err := restoreRecoveredConversation(e.conversation, recovered); err != nil {
		return false, err
	}
	switch recovered.Run.Status {
	case protocol.RunStatusFinished:
		return false, errorForOutcome(recovered.Run.Outcome)
	case protocol.RunStatusWaiting:
		if err := e.resume(ctx, turn, recovered.Snapshot.Interrupts, recovered.Run.ID); err != nil {
			return false, err
		}
	case protocol.RunStatusRunning:
		e.current = recovered.Stream
	}
	return true, nil
}

func restoreRecoveredConversation(projection *conversation.Conversation, recovered Recovery) error {
	if recovered.Run.Status == protocol.RunStatusRunning {
		return projection.RestoreAttachedSnapshot(recovered.Snapshot, recovered.Stream)
	}
	return projection.RestoreSnapshot(recovered.Snapshot)
}

type followResult struct {
	err     error
	applied int
}

func consume(stream conversation.EventStream, projection *conversation.Conversation, renderer Renderer) followResult {
	var followed followResult
	for event, streamErr := range stream {
		if streamErr != nil {
			followed.err = streamErr
			break
		}
		result, err := projection.ApplyRunEvent(event)
		if err != nil {
			followed.err = fmt.Errorf("accept runtime event %s: %w", event.EventID, err)
			break
		}
		if !result.Applied {
			continue
		}
		followed.applied++
		if err := renderer.Render(event); err != nil {
			followed.err = err
			break
		}
		if _, finished := event.Event.(conversation.SegmentFinished); finished && event.RunID == projection.RunID() {
			return followed
		}
	}
	return followed
}

type OutcomeError struct{ Outcome conversation.Outcome }

func (o *OutcomeError) Error() string {
	if detail := o.Outcome.Explanation(); detail != "" {
		return "run " + string(o.Outcome.Status) + ": " + detail
	}
	return "run " + string(o.Outcome.Status)
}

func errorForOutcome(outcome conversation.Outcome) error {
	if outcome.Status == runoutcome.Completed {
		return nil
	}
	return &OutcomeError{Outcome: outcome}
}

func UnattendedAnswers(approveAll bool, sessionID string) func(context.Context, []conversation.Interrupt) ([]conversation.InterruptAnswer, error) {
	return func(_ context.Context, interrupts []conversation.Interrupt) ([]conversation.InterruptAnswer, error) {
		answers := make([]conversation.InterruptAnswer, 0, len(interrupts))
		for _, interrupt := range interrupts {
			switch item := interrupt.(type) {
			case conversation.Approval:
				answers = append(answers, conversation.InterruptAnswer{ItemID: item.ItemID, Answer: approvalAnswer(approveAll)})
			case conversation.Question:
				return nil, &interruptRequiredError{title: item.Title, sessionID: sessionID}
			default:
				return nil, fmt.Errorf("%w: %T", conversation.ErrUnsupportedInterrupt, interrupt)
			}
		}
		return answers, nil
	}
}

func approvalAnswer(approveAll bool) conversation.ApprovalAnswer {
	if approveAll {
		return conversation.ApprovalAnswer{Decision: protocol.ApprovalApprove}
	}
	return conversation.ApprovalAnswer{
		Decision: protocol.ApprovalDeny,
		Reason:   "declined: this run is unattended (rerun with --approve-all to allow it)",
	}
}

type interruptRequiredError struct {
	title     string
	sessionID string
}

func (i *interruptRequiredError) Error() string {
	return fmt.Sprintf("run needs answers to %q; continue it interactively with --session %s", i.title, i.sessionID)
}

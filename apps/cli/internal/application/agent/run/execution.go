package run

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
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
	Update(conversation.SessionUpdate) error
	Close() error
}

type SessionReader interface {
	GetSession(context.Context, string) (conversation.SessionSnapshot, error)
	ReadSessionTranscript(context.Context, string) (conversation.SessionSnapshot, error)
}

type Lifecycle interface {
	OpeningSource
	Observer
	CancelRun(context.Context, conversation.CancelRun) (protocol.Cancellation, error)
}

type Runtime interface {
	Lifecycle
	CommandStore() (*workbench.Store, error)
	SessionReader
}

type Invocation struct {
	Runtime          Runtime
	Renderer         Renderer
	Start            authoring.RunStartParameters
	Input            []protocol.InputBlock
	AnswerInterrupts func(context.Context, []conversation.Interrupt) (conversation.InterruptDecisions, error)

	ReplayPolicy mutation.ReplayPolicy
}

// Each one-shot invocation expresses a new intent. Retain its identity for
// inspection after exit without copying the prompt or interactive answers.
func (invocation Invocation) once[T any](method string, id authoring.CommandID, dispatch func(authoring.ReplayGuard) (T, error)) (T, error) {
	var zero T
	store, err := invocation.Runtime.CommandStore()
	if err != nil {
		return zero, err
	}
	claim, err := store.ClaimWrite(invocation.ReplayPolicy, workbench.Write{Method: method, Once: id})
	if err != nil {
		return zero, err
	}
	result, err := dispatch(claim.Replay)
	settled := err == nil || mutation.DefinitelyRejected(err) || errors.Is(err, conversation.ErrOpeningRetired) || errors.Is(err, ErrNotAccepted)
	if cleanup := claim.Finish(settled); cleanup != nil {
		err = errors.Join(err, fmt.Errorf("settle %s command %s: %w", method, id, cleanup))
	}
	if !settled {
		return zero, fmt.Errorf("%s command %s: %w", method, id, err)
	}
	return result, err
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
	defer func() { runErr = errors.Join(runErr, invocation.Renderer.Close()) }()
	target, err := invocation.Runtime.PrepareStart(ctx, invocation.Start)
	if err != nil {
		return err
	}
	command := authoring.StartRun{CommandID: invocation.Start.CommandID, Target: target, Options: invocation.Start.Options.Clone(), Input: invocation.Input}
	if err := command.Validate(); err != nil {
		return err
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
	if err := context.Cause(ctx); err != nil {
		return err
	}
	opened, err := invocation.once("runs.start", command.CommandID, func(guard authoring.ReplayGuard) (Opening, error) {
		return start(observationCtx, invocation.Runtime, command, guard, invocation.ReplayPolicy)
	})
	if err != nil {
		if ctx.Err() != nil && !errors.Is(context.Cause(ctx), ErrViewDetached) && mutation.OutcomeUnknown(err) {
			return &CancellationError{cause: fmt.Errorf("confirm opening before cancellation: %w", err)}
		}
		return err
	}
	watcher := watchCancellation(ctx, invocation, opened.SessionID, opened.RootRunID)
	defer func() { runErr = errors.Join(runErr, watcher.Finish()) }()
	run := conversation.Run{ID: opened.RootRunID, SessionID: opened.SessionID, Lineage: conversation.RootRunLineage()}
	if beginErr := invocation.Renderer.Begin(run, invocation.Start.Options); beginErr != nil {
		return beginErr
	}

	follow := Follow{Source: invocation.Runtime, SessionID: opened.SessionID, RootRunID: opened.RootRunID, Update: invocation.Renderer.Update}
	for {
		snapshot, err := follow.UntilBoundary(observationCtx)
		if err != nil {
			return err
		}
		root, ok := snapshot.RunByID(opened.RootRunID)
		if !ok {
			return conversation.ErrNotFound
		}
		if root.Status == protocol.RunStatusFinished {
			return errorForOutcome(root.Outcome)
		}
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		decisions, err := invocation.AnswerInterrupts(ctx, snapshot.Interrupts)
		if err != nil {
			return err
		}
		if !conversation.InterruptsEqual(snapshot.Interrupts, decisions.Interrupts()) {
			return conversation.ErrRequestClosed
		}
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		answer := conversation.RespondRun{CommandID: mutation.NewCommandID(), Decisions: decisions}
		if _, err := invocation.once("runs.respond", answer.CommandID, func(guard authoring.ReplayGuard) (Opening, error) {
			return respond(observationCtx, invocation.Runtime, answer, guard, invocation.ReplayPolicy)
		}); err != nil {
			return err
		}
	}
}

type cancellationWatcher struct {
	exit   chan struct{}
	result chan error
}

func watchCancellation(
	ctx context.Context,
	invocation Invocation,
	sessionID, runID string,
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
		if err := cancelRequestedRun(ctx, invocation, sessionID, runID); err != nil {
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
	invocation Invocation,
	sessionID, runID string,
) error {
	cancelCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cancellationTimeout)
	defer cancel()
	snapshot, err := invocation.Runtime.GetSession(cancelCtx, sessionID)
	if err != nil {
		return err
	}
	_, err = invocation.Runtime.CancelRun(cancelCtx, conversation.CancelRun{
		SessionKey: snapshot.Session.Key(), RunID: runID, Reason: "CLI execution canceled",
	})
	if errors.Is(err, conversation.ErrRunFinished) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cancel requested run %s: %w", runID, err)
	}
	return nil
}

type OutcomeError struct{ Outcome conversation.Outcome }

func (o *OutcomeError) Error() string {
	if detail := o.Outcome.Explanation(); detail != "" {
		return "run " + string(o.Outcome.Kind) + ": " + detail
	}
	return "run " + string(o.Outcome.Kind)
}

func errorForOutcome(outcome conversation.Outcome) error {
	if outcome.Kind == runoutcome.Completed {
		return nil
	}
	return &OutcomeError{Outcome: outcome}
}

func UnattendedAnswers(approveAll bool) func(context.Context, []conversation.Interrupt) (conversation.InterruptDecisions, error) {
	return func(_ context.Context, interrupts []conversation.Interrupt) (conversation.InterruptDecisions, error) {
		answers := make(conversation.InterruptDecisions, 0, len(interrupts))
		for _, interrupt := range interrupts {
			switch item := interrupt.(type) {
			case conversation.Approval:
				answers = append(answers, conversation.InterruptDecision{Interrupt: item, Answer: approvalAnswer(approveAll)})
			case conversation.Question:
				return nil, &interruptRequiredError{title: item.Title, sessionID: item.SessionID}
			default:
				return nil, fmt.Errorf("%w: %T", conversation.ErrUnsupportedInterrupt, interrupt)
			}
		}
		return answers, nil
	}
}

func approvalAnswer(approveAll bool) conversation.ApprovalAnswer {
	if approveAll {
		return conversation.ApprovalAnswer{Decision: protocol.DecisionAllow}
	}
	return conversation.ApprovalAnswer{
		Decision: protocol.DecisionDeny,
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

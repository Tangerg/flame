package run

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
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
	Commands
	Observer
	PrepareStart(context.Context, authoring.Destination) (protocol.StartTarget, error)
	CancelRun(context.Context, conversation.CancelRun) (protocol.Cancellation, error)
}

type Runtime interface {
	Lifecycle
	Journal() (*journal.Journal, error)
	SessionReader
}

type Invocation struct {
	Runtime          Runtime
	Renderer         Renderer
	Destination      authoring.Destination
	Options          authoring.RunOptions
	Input            []protocol.InputBlock
	AnswerInterrupts func(context.Context, []conversation.Interrupt) (conversation.InterruptDecisions, error)
}

// Each one-shot invocation expresses a new intent. Retain its identity for
// inspection after exit without copying the prompt or interactive answers.
func (invocation Invocation) once(ctx context.Context, method string, delivery mutation.Delivery[Admission]) (Admission, error) {
	commands, err := invocation.Runtime.Journal()
	if err != nil {
		return Admission{}, err
	}
	return commands.Reserve(journal.Write{Method: method}, func(command mutation.Command) (Admission, error) {
		return begin(ctx, delivery, command)
	})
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
	defer func() { runErr = errors.Join(runErr, invocation.Renderer.Close()) }()
	target, err := invocation.Runtime.PrepareStart(ctx, invocation.Destination)
	if err != nil {
		return err
	}
	request := authoring.StartRun{Target: target, Options: invocation.Options, Input: invocation.Input}
	if err := request.Validate(); err != nil {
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
	opened, err := invocation.once(observationCtx, "runs.start", invocation.Runtime.StartRun(request))
	if err == nil && opened.Retired {
		err = fmt.Errorf("%w: run %s has been removed", conversation.ErrNotFound, opened.RootRunID)
	}
	if err != nil {
		if ctx.Err() != nil && !errors.Is(context.Cause(ctx), ErrViewDetached) && errors.Is(err, mutation.ErrOutcomeUnknown) {
			return &CancellationError{cause: fmt.Errorf("confirm opening before cancellation: %w", err)}
		}
		return err
	}
	watcher := watchCancellation(ctx, invocation, opened.SessionID, opened.RootRunID)
	defer func() { runErr = errors.Join(runErr, watcher.Finish()) }()
	run := conversation.Run{ID: opened.RootRunID, SessionID: opened.SessionID, Lineage: conversation.RootRunLineage()}
	if beginErr := invocation.Renderer.Begin(run, invocation.Options); beginErr != nil {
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
		if _, err := invocation.once(observationCtx, "runs.respond", invocation.Runtime.RespondRun(decisions)); err != nil {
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
	if err != nil {
		return fmt.Errorf("cancel requested run %s: %w", runID, err)
	}
	return nil
}

type OutcomeError struct{ Outcome conversation.Outcome }

func (o *OutcomeError) Error() string { return "run " + o.Outcome.String() }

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
			if _, ok := interrupt.(conversation.Approval); !ok {
				return nil, &interruptRequiredError{title: interrupt.Heading(), sessionID: interrupt.Target().SessionID}
			}
			answers = append(answers, conversation.InterruptDecision{Interrupt: interrupt, Answer: approvalAnswer(approveAll)})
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

package execution

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

const (
	lossCorrelation = "flame.loss:"
	stopCorrelation = "flame.stop"
)

// stopCancellation hands Scope the reason a Run is stopped for. Every member the
// stop ends reads it from its own termination, also after a restart. Scope wants
// a reason, so the correlation tells the caller's own words from the stand-in.
func stopCancellation(target scoperun.ProcessID, reason string) scoperun.Cancellation {
	if reason == "" {
		return scoperun.Cancellation{Target: target, Reason: "run cancellation requested"}
	}
	return scoperun.Cancellation{Target: target, Reason: reason, CorrelationID: stopCorrelation}
}

func stopReason(termination scoperun.Termination) string {
	if termination.CorrelationID() != stopCorrelation {
		return ""
	}
	return termination.Reason()
}

// A tree the Runtime cannot continue is stopped with its loss, so every member
// reads the loss from its own termination.
func lossCancellation(root scoperun.ProcessID, loss run.Loss) scoperun.Cancellation {
	return scoperun.Cancellation{Target: root, Reason: loss.Detail, CorrelationID: lossCorrelation + string(loss.Reason)}
}

func lossFromTermination(termination scoperun.Termination) (run.Loss, bool) {
	reason, lost := strings.CutPrefix(termination.CorrelationID(), lossCorrelation)
	return run.Loss{Reason: run.LossReason(reason), Detail: run.Diagnostic(errors.New(termination.Reason()))}, lost
}

func (i *interactionSession) awaitDispatchSegment(ctx context.Context) error {
	i.state.mu.Lock()
	gates := [...]chan struct{}{i.state.boundaryGate, i.state.investigationGate}
	i.state.mu.Unlock()
	for _, gate := range gates {
		if gate == nil {
			continue
		}
		select {
		case <-gate:
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-i.lifetime.releasing.Done():
			return errInteractionReleased
		}
	}
	return context.Cause(ctx)
}

func (i *InteractionExecutor) SubmitSteer(ctx context.Context, ref runs.ExecutorRef, input runs.PreparedSteer) error {
	session, err := i.sessions.require(ref)
	if err != nil {
		return err
	}
	process := session.state.processHandle()
	if process == nil {
		return runs.ErrExecutorNotLive
	}
	command := input.Acceptance()
	if command.SessionID != session.start.SessionID || command.RunID != session.start.RunID {
		return errors.New("execution: steer command addresses another run")
	}
	signal, err := steerSignal(command.UserItemID, input.Message())
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	// Scope can commit after the caller disconnects. Keep the command
	// key and its input until DeliverSignals decides admission.
	session.state.mu.Lock()
	session.state.steerRequests[signal.ID()] = input
	session.state.mu.Unlock()
	defer func() {
		session.state.mu.Lock()
		delete(session.state.steerRequests, signal.ID())
		session.state.mu.Unlock()
	}()
	_, err = process.DeliverSignals(runExecutionContext(context.WithoutCancel(ctx), session.start), signal)
	if errors.Is(err, scoperun.ErrSignalConflict) {
		return fmt.Errorf("%w: %w", runs.ErrCommandKeyConflict, err)
	}
	if err != nil {
		return fmt.Errorf("execution: deliver interaction steer signal: %w", err)
	}
	return nil
}

func steerSignal(id identity.ItemID, message chat.Message) (scoperun.Signal, error) {
	signalID, err := scoperun.ParseSignalID(id.String())
	if err != nil {
		return scoperun.Signal{}, fmt.Errorf("execution: construct interaction steer identity: %w", err)
	}
	signal, err := interaction.NewSteerSignal(signalID, message)
	if err != nil {
		return scoperun.Signal{}, fmt.Errorf("execution: construct interaction steer signal: %w", err)
	}
	return signal, nil
}

// Resume input joins the root mailbox before any answer settles a wait, so
// Scope orders it with Steer inputs by admission and applies it after the
// settled Tool results.
func (i *interactionSession) queueResumeInput(ctx context.Context, input runs.ResumeInput) error {
	signal, err := steerSignal(input.ItemID(), input.Message())
	if err != nil {
		return err
	}
	if _, err := i.engine.Process(i.rootID).DeliverSignals(runExecutionContext(ctx, i.start), signal); err != nil {
		return fmt.Errorf("execution: deliver resume input signal: %w", err)
	}
	return nil
}

// Scope orders delivery. The Run owns the input behind each signal,
// including a steer admitted by an earlier Runtime.
func (i *interactionSession) dispatchInputs(ctx context.Context, signals []scoperun.SignalID) ([]runs.AppliedUserInput, error) {
	if len(signals) == 0 {
		return nil, nil
	}
	items := make([]identity.ItemID, len(signals))
	for n, signal := range signals {
		id, err := identity.ParseItem(signal.String())
		if err != nil {
			return nil, fmt.Errorf("execution: model input signal: %w", err)
		}
		items[n] = id
	}
	return i.executionTrees.InputsForDispatch(ctx, i.start.RunID, items)
}

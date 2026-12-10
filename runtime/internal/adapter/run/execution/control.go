package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

const modelProcessStopReason = "model call cannot continue"
const modelStopCorrelation = "flame.model-stop"
const unresolvedEffectsCorrelation = "flame.unresolved-effects"

func steerSignalID(itemID identity.ItemID) (scoperun.SignalID, error) {
	if err := itemID.Validate(); err != nil {
		return scoperun.SignalID{}, err
	}
	return scoperun.ParseSignalID("steer:" + itemID.String())
}

// A waiting Run can be retired once. Its durable product ID identifies that
// transition when an accepted cancellation is restored after a restart.
func waitingControl(request runs.WaitingSubtreeCancellationRequest) (scoperun.Cancellation, error) {
	runID, member := request.Target()
	target, err := scoperun.ParseProcessID(member)
	if err != nil {
		return scoperun.Cancellation{}, err
	}
	return scoperun.Cancellation{Target: target, Reason: run.Diagnostic(errors.New(request.Reason())), CorrelationID: "waiting:" + runID.String()}, nil
}

func cancellationFromTermination(termination scoperun.Termination) (runs.CancellationID, bool) {
	switch termination.Cause() {
	case scoperun.TerminationCauseHostCancellation, scoperun.TerminationCauseParentCancellation:
	default:
		return runs.CancellationID{}, false
	}
	return runs.ParseCancellationID(termination.CorrelationID())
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

func (i *interactionSession) stopModelProcess(ctx context.Context, processID scoperun.ProcessID) error {
	process, found := i.engine.Process(processID)
	if !found {
		return fmt.Errorf("execution: model process %s is unavailable", processID)
	}
	controlCtx, cancel := i.lifetime.publicationContext(ctx)
	defer cancel()
	if err := process.Cancel(controlCtx, scoperun.Cancellation{Target: processID, Reason: modelProcessStopReason, CorrelationID: modelStopCorrelation}); err != nil && !errors.Is(err, scoperun.ErrProcessFinished) {
		return fmt.Errorf("execution: stop model process: %w", err)
	}
	return nil
}

func (i *interactionSession) submitSteer(
	ctx context.Context,
	prepared runs.PreparedSteer,
) (identity.ItemID, error) {
	if err := ctx.Err(); err != nil {
		return identity.ItemID{}, err
	}
	process := i.state.processHandle()
	if process == nil {
		return identity.ItemID{}, runs.ErrExecutorNotLive
	}
	if command, bound := prepared.Command(); bound && (command.SessionID != i.start.SessionID || command.RunID != i.start.RunID) {
		return identity.ItemID{}, errors.New("execution: steer command addresses another Run")
	}
	signalID, signal, err := steerSignal(prepared)
	if err != nil {
		return identity.ItemID{}, err
	}
	// Rejected duplicate dispatch must never erase or replace the original
	// mapping while Scope is committing or applying that same Signal.
	release, err := i.steerAdmissions.Acquire(ctx, signalID.String())
	if err != nil {
		return identity.ItemID{}, err
	}
	defer release()
	if err := i.deliverSteer(ctx, process, signalID, signal, prepared); err != nil {
		return identity.ItemID{}, err
	}
	return prepared.ItemID(), nil
}

func steerSignal(input runs.AppliedUserInput) (scoperun.SignalID, scoperun.Signal, error) {
	signalID, err := steerSignalID(input.ItemID())
	if err != nil {
		return scoperun.SignalID{}, scoperun.Signal{}, fmt.Errorf("execution: construct Interaction steer identity: %w", err)
	}
	message, err := runs.MaterializeUserMessage(input.Input())
	if err != nil {
		return scoperun.SignalID{}, scoperun.Signal{}, err
	}
	signal, err := interaction.NewSteerSignal(signalID, message)
	if err != nil {
		return scoperun.SignalID{}, scoperun.Signal{}, fmt.Errorf("execution: construct Interaction steer Signal: %w", err)
	}
	return signalID, signal, nil
}

func (i *interactionSession) deliverSteer(ctx context.Context, process *scoperun.Handle[scoperun.Payload], signalID scoperun.SignalID, signal scoperun.Signal, prepared runs.PreparedSteer) error {
	i.state.mu.Lock()
	prior, present := i.state.pendingInputs[signalID]
	i.state.mu.Unlock()
	if present {
		if steer, ok := prior.(runs.PreparedSteer); !ok || !steer.Equal(prepared) {
			return runs.ErrCommandKeyConflict
		}
	}
	if !present {
		i.state.mu.Lock()
		i.state.pendingInputs[signalID] = prepared
		i.state.mu.Unlock()
	}
	accepted, deliverErr := process.DeliverSignals(
		runExecutionContext(ctx, i.scope, i.start), signal,
	)
	if deliverErr != nil {
		// A context error only reports that the caller stopped waiting. Engine may
		// already have accepted the command, so retain its exact product mapping
		// until a committed model request attributes it or the session is released.
		if !present && !errors.Is(deliverErr, context.Canceled) &&
			!errors.Is(deliverErr, context.DeadlineExceeded) {
			i.removePendingInput(signalID)
		}
		if errors.Is(deliverErr, scoperun.ErrSignalConflict) {
			return fmt.Errorf("%w: %w", runs.ErrCommandKeyConflict, deliverErr)
		}
		return fmt.Errorf("execution: deliver Interaction steer Signal: %w", deliverErr)
	}
	// An exact duplicate was admitted earlier; its own delivery owns the mapping.
	if !accepted && !present {
		i.removePendingInput(signalID)
	}
	return nil
}

func (i *interactionSession) removePendingInput(signalID scoperun.SignalID) {
	i.state.mu.Lock()
	delete(i.state.pendingInputs, signalID)
	i.state.mu.Unlock()
}

func (i *interactionSession) hasPendingInputs() bool {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	return len(i.state.pendingInputs) != 0
}

// Resume input joins the root mailbox before any answer settles a wait, so
// Scope orders it with Steer inputs by admission and applies it after the
// settled Tool results.
func (i *interactionSession) queueResumeInput(ctx context.Context, input runs.ResumeInput) error {
	signalID, signal, err := steerSignal(input)
	if err != nil {
		return err
	}
	process, found := i.engine.Process(i.rootID)
	if !found {
		return fmt.Errorf("%w: root Interaction Process is unavailable", runs.ErrExecutorStateLost)
	}
	i.state.mu.Lock()
	i.state.pendingInputs[signalID] = input
	i.state.mu.Unlock()
	if _, err := process.DeliverSignals(runExecutionContext(ctx, i.scope, i.start), signal); err != nil {
		return fmt.Errorf("execution: deliver Resume input Signal: %w", err)
	}
	return nil
}

func (i *interactionSession) commitAppliedInputs(
	ctx context.Context,
	member runs.ExecutorMember,
	applied []scoperun.SignalID,
) error {
	inputs, signals := i.capturePendingInputs(applied)
	if len(inputs.Inputs) == 0 {
		return nil
	}
	if err := i.commitFact(ctx, member, inputs); err != nil {
		return fmt.Errorf("execution: commit applied Interaction inputs: %w", err)
	}
	i.state.mu.Lock()
	for _, signal := range signals {
		delete(i.state.pendingInputs, signal)
	}
	i.state.mu.Unlock()
	return nil
}

// Scope applies steer Signals in mailbox order, so applied inputs follow that
// order rather than any of their own.
func (i *interactionSession) capturePendingInputs(applied []scoperun.SignalID) (runs.UserInputsApplied, []scoperun.SignalID) {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	var inputs runs.UserInputsApplied
	var signals []scoperun.SignalID
	for _, signal := range applied {
		if input, queued := i.state.pendingInputs[signal]; queued {
			signals = append(signals, signal)
			inputs.Inputs = append(inputs.Inputs, input)
		}
	}
	return inputs, signals
}

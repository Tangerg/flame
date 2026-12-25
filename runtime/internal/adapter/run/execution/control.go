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
)

const (
	lossCorrelation = "flame.loss:"
	stopCorrelation = "flame.stop"
)

func steerSignalID(itemID identity.ItemID) (scoperun.SignalID, error) {
	if err := itemID.Validate(); err != nil {
		return scoperun.SignalID{}, err
	}
	return scoperun.ParseSignalID("steer:" + itemID.String())
}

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

func waitingStop(request runs.WaitingSubtreeCancellationRequest) (scoperun.Cancellation, error) {
	target, err := scoperun.ParseProcessID(request.MemberID())
	if err != nil {
		return scoperun.Cancellation{}, err
	}
	return stopCancellation(target, request.Reason()), nil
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
	if command := prepared.Command(); command.SessionID != i.start.SessionID || command.RunID != i.start.RunID {
		return identity.ItemID{}, errors.New("execution: steer command addresses another Run")
	}
	signal, err := steerSignal(prepared)
	if err != nil {
		return identity.ItemID{}, err
	}
	// Rejected duplicate dispatch must never erase or replace the original
	// mapping while Scope is committing or applying that same Signal.
	release, err := i.steerAdmissions.Acquire(ctx, signal.ID().String())
	if err != nil {
		return identity.ItemID{}, err
	}
	defer release()
	if err := i.deliverSteer(ctx, process, signal, prepared); err != nil {
		return identity.ItemID{}, err
	}
	return prepared.ItemID(), nil
}

func steerSignal(input runs.AppliedUserInput) (scoperun.Signal, error) {
	signalID, err := steerSignalID(input.ItemID())
	if err != nil {
		return scoperun.Signal{}, fmt.Errorf("execution: construct Interaction steer identity: %w", err)
	}
	message, err := runs.MaterializeUserMessage(input.Input())
	if err != nil {
		return scoperun.Signal{}, err
	}
	signal, err := interaction.NewSteerSignal(signalID, message)
	if err != nil {
		return scoperun.Signal{}, fmt.Errorf("execution: construct Interaction steer Signal: %w", err)
	}
	return signal, nil
}

func (i *interactionSession) deliverSteer(ctx context.Context, process *scoperun.Handle[scoperun.Payload], signal scoperun.Signal, prepared runs.PreparedSteer) error {
	signalID := signal.ID()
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
	signal, err := steerSignal(input)
	if err != nil {
		return err
	}
	i.state.mu.Lock()
	i.state.pendingInputs[signal.ID()] = input
	i.state.mu.Unlock()
	if _, err := i.engine.Process(i.rootID).DeliverSignals(runExecutionContext(ctx, i.scope, i.start), signal); err != nil {
		return fmt.Errorf("execution: deliver Resume input Signal: %w", err)
	}
	return nil
}

func (i *interactionSession) commitAppliedInputs(
	ctx context.Context,
	member runs.ExecutorMember,
	applied []scoperun.SignalID,
) ([]identity.ItemID, error) {
	inputs, signals := i.capturePendingInputs(applied)
	if len(inputs.Inputs) == 0 {
		return nil, nil
	}
	if err := i.commitFact(ctx, member, inputs); err != nil {
		return nil, fmt.Errorf("execution: commit applied Interaction inputs: %w", err)
	}
	ids := make([]identity.ItemID, len(signals))
	i.state.mu.Lock()
	for index, signal := range signals {
		ids[index] = inputs.Inputs[index].ItemID()
		delete(i.state.pendingInputs, signal)
	}
	i.state.mu.Unlock()
	return ids, nil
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

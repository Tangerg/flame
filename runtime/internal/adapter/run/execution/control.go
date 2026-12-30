package execution

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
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
		return identity.ItemID{}, errors.New("execution: steer command addresses another run")
	}
	signal, err := steerSignal(prepared.ItemID(), prepared.Input())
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

func steerSignal(id identity.ItemID, content []transcript.ContentBlock) (scoperun.Signal, error) {
	signalID, err := scoperun.ParseSignalID(id.String())
	if err != nil {
		return scoperun.Signal{}, fmt.Errorf("execution: construct interaction steer identity: %w", err)
	}
	message, err := runs.MaterializeUserMessage(content)
	if err != nil {
		return scoperun.Signal{}, err
	}
	signal, err := interaction.NewSteerSignal(signalID, message)
	if err != nil {
		return scoperun.Signal{}, fmt.Errorf("execution: construct interaction steer signal: %w", err)
	}
	return signal, nil
}

func (i *interactionSession) deliverSteer(ctx context.Context, process *scoperun.Handle[scoperun.Payload], signal scoperun.Signal, prepared runs.PreparedSteer) error {
	signalID := signal.ID()
	i.state.mu.Lock()
	prior, present := i.state.steerRequests[signalID]
	if !present {
		i.state.steerRequests[signalID] = prepared
	}
	i.state.mu.Unlock()
	if present && !prior.Equal(prepared) {
		return runs.ErrCommandKeyConflict
	}
	accepted, err := process.DeliverSignals(runExecutionContext(ctx, i.start), signal)
	// A caller can stop waiting before Scope commits the signal. Only a
	// definitive refusal or duplicate can withdraw this delivery's request.
	if !accepted && !present && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		i.state.mu.Lock()
		delete(i.state.steerRequests, signalID)
		i.state.mu.Unlock()
	}
	if errors.Is(err, scoperun.ErrSignalConflict) {
		return fmt.Errorf("%w: %w", runs.ErrCommandKeyConflict, err)
	}
	if err != nil {
		return fmt.Errorf("execution: deliver interaction steer signal: %w", err)
	}
	return nil
}

// Resume input joins the root mailbox before any answer settles a wait, so
// Scope orders it with Steer inputs by admission and applies it after the
// settled Tool results.
func (i *interactionSession) queueResumeInput(ctx context.Context, input runs.ResumeInput) error {
	signal, err := steerSignal(input.ItemID(), input.Input())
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

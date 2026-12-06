package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	corechat "github.com/Tangerg/scope/core/chat"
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

func steerSignal(prepared runs.PreparedSteer) (scoperun.SignalID, scoperun.Signal, error) {
	signalID, err := steerSignalID(prepared.ItemID())
	if err != nil {
		return scoperun.SignalID{}, scoperun.Signal{}, fmt.Errorf("execution: construct Interaction steer identity: %w", err)
	}
	message, err := runs.MaterializeUserMessage(prepared.Input())
	if err != nil {
		return scoperun.SignalID{}, scoperun.Signal{}, err
	}
	signal, err := materializeSteerSignal(signalID, message)
	if err != nil {
		return scoperun.SignalID{}, scoperun.Signal{}, fmt.Errorf("execution: construct Interaction steer Signal: %w", err)
	}
	return signalID, signal, nil
}

func (i *interactionSession) deliverSteer(ctx context.Context, process *scoperun.Handle[scoperun.Payload], signalID scoperun.SignalID, signal scoperun.Signal, prepared runs.PreparedSteer) error {
	i.state.mu.Lock()
	prior, present := i.state.pendingSteers[signalID]
	i.state.mu.Unlock()
	if present && !prior.Equal(prepared) {
		return runs.ErrCommandKeyConflict
	}
	committed, err := i.committedTree(ctx, process.ID().Root())
	if err != nil {
		return err
	}
	matched, err := exactSignalAdmission(committed, process.ID(), signal)
	if err != nil {
		return errors.Join(runs.ErrCommandKeyConflict, err)
	}
	if matched {
		return nil
	}
	if !present {
		i.state.mu.Lock()
		i.state.pendingSteers[signalID] = prepared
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
			i.removePendingSteer(signalID)
		}
		return fmt.Errorf("execution: deliver Interaction steer Signal: %w", deliverErr)
	}
	if !accepted {
		tree, err := i.committedTree(ctx, process.ID().Root())
		if err != nil {
			return err
		}
		matched, err := exactSignalAdmission(tree, process.ID(), signal)
		if err != nil {
			return err
		}
		if !matched {
			return errors.New("execution: steer duplicate has no exact admission receipt")
		}
	}
	return nil
}

func (i *interactionSession) removePendingSteer(signalID scoperun.SignalID) {
	i.state.mu.Lock()
	delete(i.state.pendingSteers, signalID)
	i.state.mu.Unlock()
}

func (i *interactionSession) commitAppliedInputs(
	ctx context.Context,
	member runs.ExecutorMember,
	prepared, late []corechat.Message,
) error {
	applied, err := i.captureAppliedInputs(prepared, late)
	if err != nil || len(applied.fact.Inputs) == 0 {
		return err
	}
	if err := i.commitFact(ctx, member, applied.fact); err != nil {
		return fmt.Errorf("execution: commit applied Interaction inputs: %w", err)
	}
	i.state.mu.Lock()
	for signal := range applied.steers {
		delete(i.state.pendingSteers, signal)
	}
	i.state.pendingResumeInputs = slices.Delete(i.state.pendingResumeInputs, 0, applied.resumeCount)
	i.state.mu.Unlock()
	return nil
}

type appliedInputs struct {
	fact        runs.UserInputsApplied
	steers      map[scoperun.SignalID]struct{}
	resumeCount int
}

func (i *interactionSession) captureAppliedInputs(prepared, late []corechat.Message) (appliedInputs, error) {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	if len(i.state.pendingSteers) == 0 && len(i.state.pendingResumeInputs) == 0 {
		return appliedInputs{}, nil
	}
	applied := appliedInputs{
		steers:      make(map[scoperun.SignalID]struct{}),
		resumeCount: len(i.state.pendingResumeInputs),
	}
	if err := applied.appendSteers(prepared, i.state.pendingSteers); err != nil {
		return appliedInputs{}, err
	}
	// Scope appends steering received during preparation after the prepared context,
	// whose final messages are the queued Resume inputs.
	for _, input := range i.state.pendingResumeInputs {
		applied.fact.Inputs = append(applied.fact.Inputs, input)
	}
	if err := applied.appendSteers(late, i.state.pendingSteers); err != nil {
		return appliedInputs{}, err
	}
	return applied, nil
}

func (a *appliedInputs) appendSteers(messages []corechat.Message, pending map[scoperun.SignalID]runs.PreparedSteer) error {
	for _, message := range messages {
		signal, found, err := message.Metadata.Decode[scoperun.SignalID](steerMetadataKey)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		if !signal.Valid() {
			return errors.New("execution: context contains an invalid steer identity")
		}
		steer, queued := pending[signal]
		if !queued {
			continue
		}
		if _, duplicate := a.steers[signal]; duplicate {
			return fmt.Errorf("execution: model request repeats pending steer Signal %s", signal)
		}
		a.steers[signal] = struct{}{}
		a.fact.Inputs = append(a.fact.Inputs, steer)
	}
	return nil
}

func (i *interactionSession) pendingResumeMessages(processID scoperun.ProcessID) ([]corechat.Message, error) {
	if processID != i.rootID {
		return nil, nil
	}
	i.state.mu.Lock()
	inputs := slices.Clone(i.state.pendingResumeInputs)
	i.state.mu.Unlock()
	messages := make([]corechat.Message, 0, len(inputs))
	for _, input := range inputs {
		message, err := input.ModelMessage()
		if err != nil {
			return nil, fmt.Errorf("execution: materialize accepted Resume input %q: %w", input.ItemID(), err)
		}
		messages = append(messages, message)
	}
	return messages, nil
}

func materializeSteerSignal(id scoperun.SignalID, message corechat.Message) (scoperun.Signal, error) {
	message = message.Clone()
	if err := message.Metadata.Set(steerMetadataKey, id); err != nil {
		return scoperun.Signal{}, err
	}
	return interaction.NewSteerSignal(id, message)
}

package execution

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
	corechat "github.com/Tangerg/scope/core/chat"
)

func (i *interactionSession) executorCheckpoint(
	inspection scoperun.TreeInspection,
) (runs.ExecutorCheckpoint, error) {
	payload, err := i.captureCheckpointPayload(inspection)
	if err != nil {
		return runs.ExecutorCheckpoint{}, err
	}
	bindings, resources := i.checkpointPluginReferences()
	checkpoint := runs.ExecutorCheckpoint{
		Bindings:     bindings,
		Resources:    resources,
		RootMemberID: inspection.Root.String(), SessionID: i.scope.SessionID,
		Payload: payload, BuildID: i.buildID.String(),
	}
	if err := checkpoint.Validate(); err != nil {
		return runs.ExecutorCheckpoint{}, err
	}
	return checkpoint, nil
}

func (i *interactionSession) captureCheckpointPayload(
	inspection scoperun.TreeInspection,
) ([]byte, error) {
	i.state.mu.Lock()
	pendingInputs := maps.Clone(i.state.pendingInputs)
	var recoverable []toolCallCaptureWire
	for _, call := range i.state.toolMetadata {
		if _, held := inspection.Process(call.ProcessID); held && call.Receipt != nil {
			recoverable = append(recoverable, call.wire())
		}
	}
	i.state.mu.Unlock()
	slices.SortFunc(recoverable, func(left, right toolCallCaptureWire) int {
		return strings.Compare(left.CallID, right.CallID)
	})

	instructions, err := interactionInstructionContext(i.start.WorkingContext)
	if err != nil {
		return nil, err
	}
	toolGroups, err := i.captureToolGroups()
	if err != nil {
		return nil, err
	}
	handoff, err := i.encodeInteractionHandoff(inspection)
	if err != nil {
		return nil, err
	}
	var provider *modeladapter.ProviderCapture
	if capture, found := i.selectedChat.Capture(); found {
		provider = &capture
	}
	if instructions == nil {
		instructions = []corechat.Message{}
	}
	wire := interactionCheckpointPayloadWire{
		ToolProposals:  new(contributionBindingsWire(i.toolProposals)),
		ModelObservers: new(contributionBindingsWire(i.modelObservers)),
		ModelContexts:  new(contributionBindingsWire(i.modelContexts)),
		ModelInputs:    new(contributionBindingsWire(i.modelInputs)),
		ToolGroups:     toolGroups,
		ToolCalls:      recoverable,
		Options:        new(executionOptions(i.start.ModelSelection, i.start.Options)),
		Handoff:        handoff,
		Instructions:   &instructions,
	}
	if i.start.RestrictedTools != nil {
		wire.RestrictedTools = new(i.start.RestrictedTools.Allowed())
	}
	wire.ModelProvider, err = encodeModelProvider(provider)
	if err != nil {
		return nil, err
	}
	wire.Contexts, err = encodeInteractionModelContexts(i.calibrations.checkpoint(), handoff.Processes)
	if err != nil {
		return nil, fmt.Errorf("execution: encode Interaction model contexts: %w", err)
	}
	wire.PendingInputs, err = encodeInteractionPendingInputs(pendingInputs)
	if err != nil {
		return nil, fmt.Errorf("execution: encode pending Interaction inputs: %w", err)
	}
	return wire.encode()
}

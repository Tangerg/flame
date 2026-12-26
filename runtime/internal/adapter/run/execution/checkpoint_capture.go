package execution

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) executorCheckpoint(
	inspection scoperun.TreeInspection,
) (runs.ExecutorCheckpoint, error) {
	payload, err := i.captureCheckpointPayload(inspection)
	if err != nil {
		return runs.ExecutorCheckpoint{}, err
	}
	checkpoint := runs.ExecutorCheckpoint{
		Plugins:      i.pluginReleases(),
		RootMemberID: inspection.Root.String(), SessionID: i.start.SessionID,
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
	var recoverable []recoverableToolCallWire
	for _, call := range i.state.toolMetadata {
		kept, found := call.recoverable()
		if _, held := inspection.Process(call.ProcessID); held && found {
			recoverable = append(recoverable, kept)
		}
	}
	i.state.mu.Unlock()
	slices.SortFunc(recoverable, func(left, right recoverableToolCallWire) int {
		return strings.Compare(left.CallID, right.CallID)
	})

	toolGroups, err := i.captureToolGroups()
	if err != nil {
		return nil, err
	}
	handoff, err := i.encodeInteractionHandoff(inspection)
	if err != nil {
		return nil, err
	}
	wire := interactionCheckpointPayloadWire{
		Composition:  i.composition,
		ToolGroups:   toolGroups,
		ToolCalls:    recoverable,
		Options:      new(executionOptions(i.start.ModelSelection, i.start.Options)),
		Handoff:      handoff,
		Instructions: i.start.Instructions,
	}
	if i.start.RestrictedTools != nil {
		wire.RestrictedTools = new(i.start.RestrictedTools.Allowed())
	}
	if capture, found := i.selectedChat.Capture(); found {
		wire.ModelProvider = &capture
	}
	wire.Contexts, err = encodeInteractionModelContexts(i.calibrations.checkpoint(), handoff.Processes)
	if err != nil {
		return nil, fmt.Errorf("execution: encode Interaction model contexts: %w", err)
	}
	wire.PendingInputs = encodeInteractionPendingInputs(pendingInputs)
	return wire.encode()
}

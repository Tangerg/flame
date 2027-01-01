package execution

import (
	"context"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) dispatchCheckpoint(ctx context.Context) (runs.ExecutorCheckpoint, error) {
	inspection, err := i.inspectCommittedTree(ctx)
	if err != nil {
		return runs.ExecutorCheckpoint{}, err
	}
	return i.executorCheckpoint(inspection, nil)
}

func (i *interactionSession) executorCheckpoint(
	inspection scoperun.TreeInspection,
	interruptions []runs.MemberInterruption,
) (runs.ExecutorCheckpoint, error) {
	payload, err := i.captureCheckpointPayload(inspection, interruptions)
	if err != nil {
		return runs.ExecutorCheckpoint{}, err
	}
	checkpoint := runs.ExecutorCheckpoint{
		Plugins:       i.pluginReleases(),
		ExecutionRoot: i.start.Root(),
		Payload:       payload, BuildID: i.buildID.String(),
	}
	if err := checkpoint.Validate(); err != nil {
		return runs.ExecutorCheckpoint{}, err
	}
	return checkpoint, nil
}

func (i *interactionSession) captureCheckpointPayload(
	inspection scoperun.TreeInspection,
	interruptions []runs.MemberInterruption,
) ([]byte, error) {
	i.state.mu.Lock()
	progress := make(handoffProgress, len(inspection.Processes))
	for _, snapshot := range inspection.Processes {
		progress[snapshot.ID] = processProgress{
			Member: !i.state.deployments.interactionChild(snapshot.Program),
			Status: snapshot.Status, PreparedEffects: snapshot.Usage.PreparedEffects,
		}
	}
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

	handoff := &interactionHandoffWire{Processes: progress, Inputs: make([]scoperun.WaitID, len(interruptions))}
	for index, request := range interruptions {
		handoff.Inputs[index] = request.WaitID
	}
	wire := interactionCheckpointPayloadWire{
		ChatOrigin:   i.start.ChatOrigin,
		Composition:  i.composition,
		ToolGroups:   i.state.deployments.captureToolGroups(),
		ToolCalls:    recoverable,
		Options:      new(executionOptions(i.start.ModelSelection, i.start.Options)),
		Handoff:      handoff,
		Instructions: i.start.Instructions,
	}
	if i.start.RestrictedTools != nil {
		wire.RestrictedTools = new(i.start.RestrictedTools.Allowed())
	}
	return wire.encode()
}

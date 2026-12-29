package execution

import (
	"errors"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func decodeExecutorCheckpoint(checkpoint runs.ExecutorCheckpoint) (interactionCheckpointState, error) {
	state, err := decodeInteractionCheckpointPayload(checkpoint.Payload)
	if err != nil {
		return interactionCheckpointState{}, err
	}
	if state.handoff.rootID != checkpoint.StartID().Root() {
		return interactionCheckpointState{}, errors.New("execution: checkpoint payload names a different root")
	}
	state.plugins = slices.Clone(checkpoint.Plugins)
	return state, nil
}

func decodeRunCheckpoint(checkpoint runs.ExecutorCheckpoint, sessionID identity.SessionID, runID identity.RunID) (interactionCheckpointState, error) {
	if checkpoint.SessionID != sessionID || checkpoint.RunID != runID {
		return interactionCheckpointState{}, errors.New("execution: checkpoint belongs to a different run")
	}
	return decodeExecutorCheckpoint(checkpoint)
}

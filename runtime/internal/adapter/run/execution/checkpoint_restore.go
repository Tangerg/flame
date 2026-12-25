package execution

import (
	"errors"
	"slices"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
)

func decodeExecutorCheckpoint(checkpoint runs.ExecutorCheckpoint) (interactionCheckpointState, error) {
	state, err := decodeInteractionCheckpointPayload(checkpoint.Payload)
	if err != nil {
		return interactionCheckpointState{}, err
	}
	if state.handoff.rootID.String() != checkpoint.RootMemberID {
		return interactionCheckpointState{}, errors.New("execution: checkpoint payload names a different root")
	}
	state.plugins = slices.Clone(checkpoint.Plugins)
	return state, nil
}

func decodeRunCheckpoint(checkpoint runs.ExecutorCheckpoint, sessionID identity.SessionID, runID identity.RunID) (interactionCheckpointState, error) {
	start := interactionStartID(sessionID, runID)
	if !start.Valid() || checkpoint.SessionID != sessionID || checkpoint.RootMemberID != start.Root().String() {
		return interactionCheckpointState{}, errors.New("execution: checkpoint belongs to a different Run")
	}
	return decodeExecutorCheckpoint(checkpoint)
}

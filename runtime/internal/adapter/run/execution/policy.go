package execution

import (
	"errors"

	"github.com/samber/lo"
)

const defaultInteractionDeltaBuffer = 256

type interactionExecutionPolicy struct {
	deltaBufferCapacity int
	toolResultOffload   toolResultOffloadPolicy
}

func newInteractionExecutionPolicy(config InteractionExecutorConfig) (interactionExecutionPolicy, error) {
	deltaBuffer := lo.FromPtrOr(config.DeltaBufferCapacity, defaultInteractionDeltaBuffer)
	if deltaBuffer <= 0 {
		return interactionExecutionPolicy{}, errors.New("execution: interaction policy: delta buffer capacity must be positive")
	}
	toolResultOffload, err := newToolResultOffloadPolicy(config.ToolResultOffloadBytes)
	if err != nil {
		return interactionExecutionPolicy{}, err
	}
	return interactionExecutionPolicy{
		deltaBufferCapacity: deltaBuffer,
		toolResultOffload:   toolResultOffload,
	}, nil
}

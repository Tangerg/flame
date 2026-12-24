package execution

import (
	"context"
	"errors"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

type modelCallSource struct {
	effect   scoperun.EffectID
	program  scoperun.ProgramRef
	sequence uint64
}

func modelSource(effect scoperun.EffectRequest, sequence uint64) modelCallSource {
	return modelCallSource{effect: effect.ID(), program: effect.ProgramRef(), sequence: sequence}
}

func (s modelCallSource) valid() bool {
	return s.effect.Valid() && s.program.Valid() && s.sequence > 0
}

func dispatchedModelCall(ctx context.Context) (modelCallSource, interaction.ModelInvocation, error) {
	dispatched, ok := interaction.ModelInvocationFromContext(ctx)
	if !ok {
		return modelCallSource{}, interaction.ModelInvocation{}, errors.New("execution: model call requires its committed Interaction dispatch")
	}
	return modelSource(dispatched.Effect, dispatched.Intent().Sequence), dispatched, nil
}

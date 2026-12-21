package execution

import (
	"context"
	"errors"
	"fmt"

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

func dispatchedModelCall(ctx context.Context) (modelCallSource, interaction.ModelCallIntent, error) {
	current, ok := interaction.ModelInvocationFromContext(ctx)
	if !ok {
		return modelCallSource{}, interaction.ModelCallIntent{}, errors.New("execution: model call requires its committed Interaction dispatch")
	}
	intent := current.Intent()
	return modelSource(current.Effect, intent.Sequence), intent, nil
}

// toolAttribution reads the model proposal a committed Tool Effect executes
// from its Program's history projection.
func (i *interactionSession) toolAttribution(tree *executionTree, ref scoperun.ProgramRef, id scoperun.EffectID) (interaction.ToolAttribution, error) {
	program, found := i.state.deployments.interactions[ref]
	if !found {
		return interaction.ToolAttribution{}, fmt.Errorf("execution: Tool effect %s has no compiled Program", id)
	}
	projected, err := tree.projection(program)
	if err != nil {
		return interaction.ToolAttribution{}, err
	}
	attribution, found := projected.ToolAttribution(id)
	if !found {
		return interaction.ToolAttribution{}, fmt.Errorf("execution: missing original Tool effect %s", id)
	}
	return attribution, nil
}

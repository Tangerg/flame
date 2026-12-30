package execution

import (
	"errors"
	"strings"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/agent/workflow"
	"github.com/Tangerg/scope/core/chat"
)

const defaultDelegateDepth = 4

// The root runs its own Interaction. Each delegate runs its Interaction as
// the direct child of workflow.Adapt. A late effect must stay with that
// member even after its Run has closed.
func interactionMember(process scoperun.ProcessID) scoperun.ProcessID {
	if parent, child := process.Parent(); child {
		return parent
	}
	return process
}

func compileDelegatedInteraction(
	build scoperun.Build,
	name, revision string,
	inner scoperun.Program[interaction.Input, interaction.Output],
	instructions chat.Message,
	options chat.Options,
) (scoperun.Program[delegateInput, delegateOutput], error) {
	return workflow.Adapt(build, workflow.AdaptConfig{
		Name: name, Description: delegateDescription, Revision: revision,
		Configuration: struct {
			Instructions chat.Message
			Options      chat.Options
		}{instructions, options.Clone()},
	}, inner, func(task delegateInput) (interaction.Input, error) {
		return interaction.Input{
			Messages: []chat.Message{instructions.Clone(), chat.NewUserMessage(chat.NewTextPart(task.Instructions))},
			Options:  options.Clone(),
		}, nil
	}, reportToCaller)
}

func reportToCaller(output interaction.Output) (delegateOutput, error) {
	if output.ModelResponse == nil {
		return delegateOutput{}, errNoModelResponse
	}
	var reply strings.Builder
	for _, part := range output.ModelResponse.Message.Parts {
		switch part.Kind {
		case chat.PartText, chat.PartRefusal:
			reply.WriteString(part.Text)
		}
	}
	if strings.TrimSpace(reply.String()) == "" {
		return delegateOutput{}, errors.New("answered without text")
	}
	return delegateOutput{Reply: reply.String()}, nil
}

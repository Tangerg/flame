package execution

import (
	"errors"
	"strings"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/agent/workflow"
	corechat "github.com/Tangerg/scope/core/chat"
)

const defaultDelegateDepth = 4

func compileDelegatedInteraction(
	build scoperun.Build,
	name, revision string,
	inner scoperun.Program[interaction.Input, interaction.Output],
	instructions []corechat.Message,
	options corechat.Options,
) (scoperun.Program[delegateInput, delegateOutput], error) {
	return workflow.Adapt(build, workflow.AdaptConfig{
		Name: name, Description: delegateDescription, Revision: revision,
		Configuration: struct {
			Instructions []corechat.Message
			Options      corechat.Options
		}{cloneChatMessages(instructions), options.Clone()},
	}, inner, func(task delegateInput) (interaction.Input, error) {
		messages := cloneChatMessages(instructions)
		messages = append(messages, corechat.NewUserMessage(corechat.NewTextPart(task.Instructions)))
		return interaction.Input{Messages: messages, Options: options.Clone()}, nil
	}, reportToCaller)
}

func reportToCaller(output interaction.Output) (delegateOutput, error) {
	if output.ModelResponse == nil {
		return delegateOutput{DirectToolResults: output.DirectToolResults}, nil
	}
	var reply strings.Builder
	for _, part := range output.ModelResponse.Message.Parts {
		switch part.Kind {
		case corechat.PartText, corechat.PartRefusal:
			reply.WriteString(part.Text)
		}
	}
	if strings.TrimSpace(reply.String()) == "" {
		return delegateOutput{}, errors.New("answered without text")
	}
	return delegateOutput{Reply: reply.String()}, nil
}

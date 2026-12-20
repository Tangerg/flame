package delivery

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var messagePhases = wireVocabulary[transcript.MessagePhase, protocol.MessagePhase]{
	{transcript.MessageCommentary, protocol.MessagePhaseCommentary},
	{transcript.MessageFinalAnswer, protocol.MessagePhaseFinalAnswer},
}

func archivedFields(question transcript.Question) []protocol.QuestionField {
	fields := make([]protocol.QuestionField, len(question.Fields))
	for i, field := range question.Fields {
		var options []protocol.QuestionOption
		if len(field.Options) > 0 {
			options = make([]protocol.QuestionOption, len(field.Options))
			for j, option := range field.Options {
				options[j] = protocol.QuestionOption{
					Label: option.Label, Description: option.Description, Preview: option.Preview,
				}
			}
		}
		fields[i] = protocol.QuestionField{
			Prompt: field.Prompt, Header: field.Header, Type: protocol.QuestionFieldType(field.Kind),
			Options: options, Multiple: field.Multiple, AllowCustom: field.AllowCustom,
		}
	}
	return fields
}

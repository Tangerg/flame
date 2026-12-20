package delivery

import (
	"encoding/json/jsontext"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func presentRecordedItem(item transcript.Item, body transcript.Body) protocol.ItemFields {
	out := protocol.ItemFields{
		ID: item.ID().String(), RunID: item.RunID().String(), Status: itemStatuses.mustWire(item.Status()),
		Type: itemKinds.mustWire(item.Kind()),
	}
	if stamp := item.Decision(); stamp.By != "" {
		value := presentResolution(item)
		out.Decision = &protocol.ArtifactDecision{By: value.ResolvedBy, At: value.At, RuleID: value.RuleID, ProposalDigest: value.ProposalDigest, Reason: value.Reason}
		if stamp.By == transcript.ResolutionOwnerUser {
			out.Decision.Verdict = protocol.AnswerDecision(value.Decision)
		}
	}
	if item.Kind() != transcript.ToolCall {
		out.CreatedAt = item.OccurredAt()
	}
	switch payload := body.(type) {
	case transcript.UserMessageBody:
		out.Input = artifactInput(payload.Content)
		out.InputOrigin = protocol.UserInputOrigin(payload.Origin)
	case transcript.AgentMessageBody:
		out.Phase = messagePhases.mustWire(payload.Phase)
		out.Content = presentContents(payload.Content)
	case transcript.ReasoningBody:
		out.Text, out.Redacted = payload.Text, payload.Redacted
	case transcript.QuestionBody:
		question := presentQuestion(payload.Question)
		out.Question = &question
	case transcript.CompactionBody:
		out.Summary, out.DroppedMessages = payload.Summary, payload.DroppedMessages
	case transcript.ToolCallBody:
		out.SafetyClass = safetyClasses.mustWire(payload.SafetyClass)
		out.StartedAt = item.OccurredAt()
		out.FinishedAt = payload.FinishedAt
		if payload.ExecutionDuration != nil {
			out.DurationMillis = new(payload.ExecutionDuration.Milliseconds())
		}
	}
	return out
}

func presentContents(content []transcript.ContentBlock) []protocol.ContentBlock {
	if len(content) == 0 {
		return nil
	}
	out := make([]protocol.ContentBlock, len(content))
	for i, block := range content {
		out[i] = protocol.ContentBlock{ArtifactInput: artifactBlock(block), Citations: block.Citations}
	}
	return out
}

var itemStatuses = wireVocabulary[transcript.ItemStatus, protocol.ItemStatus]{
	{transcript.ItemRunning, protocol.ItemStatusRunning},
	{transcript.ItemCompleted, protocol.ItemStatusCompleted},
	{transcript.ItemIncomplete, protocol.ItemStatusIncomplete},
}

var messagePhases = wireVocabulary[transcript.MessagePhase, protocol.MessagePhase]{
	{transcript.MessageCommentary, protocol.MessagePhaseCommentary},
	{transcript.MessageFinalAnswer, protocol.MessagePhaseFinalAnswer},
}

var itemKinds = wireVocabulary[transcript.ItemKind, protocol.ItemType]{
	{transcript.UserMessage, protocol.ItemTypeUserMessage},
	{transcript.AgentMessage, protocol.ItemTypeAgentMessage},
	{transcript.Reasoning, protocol.ItemTypeReasoning},
	{transcript.QuestionItem, protocol.ItemTypeQuestion},
	{transcript.ToolCall, protocol.ItemTypeToolCall},
	{transcript.Compaction, protocol.ItemTypeCompaction},
}

func presentQuestion(question transcript.Question) protocol.Question {
	if review := question.Review; review != nil {
		proposal := review.Proposal
		return protocol.Question{Review: &protocol.ArtifactPlanReview{Prompt: review.Prompt, Source: proposal.Source, Steps: presentPlanStepList(proposal.Steps), Revision: proposal.Revision, UpdatedAt: proposal.UpdatedAt}}
	}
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
	return protocol.Question{Fields: fields, Answers: transcript.CloneAnswers(question.Answers)}
}

func recordedTool(invocation transcript.ToolInvocation) protocol.RecordedToolInvocation {
	var result jsontext.Value
	if invocation.Result != nil {
		result = jsontext.Value(invocation.Result.Canonical())
	}
	rejected, _ := invocation.Input.Rejected()
	return protocol.RecordedToolInvocation{
		Name: invocation.Name, Title: invocation.Title, Source: recordedSource(invocation.Source, invocation.SourceFingerprint),
		ArgumentsText: rejected, Arguments: invocation.Input.Arguments().Map(), Result: result,
	}
}

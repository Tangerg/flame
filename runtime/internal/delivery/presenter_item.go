package delivery

import (
	"encoding/json/jsontext"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func presentItem(item transcript.Item) protocol.Item {
	body := item.Body()
	out := protocol.Item{ItemFields: presentRecordedItem(item, body)}
	if call, ok := body.(transcript.ToolCallBody); ok {
		out.Tool = new(presentTool(call.Invocation))
		out.Error = presentToolFailure(call.Failure)
	}
	return out
}

func presentRecordedItem(item transcript.Item, body transcript.Body) protocol.ItemFields {
	out := protocol.ItemFields{
		ID: item.ID().String(), RunID: item.RunID().String(), Status: itemStatuses.mustWire(item.Status()),
		Type: itemKinds.mustWire(item.Kind()),
	}
	if item.Kind() != transcript.ToolCall {
		out.CreatedAt = item.OccurredAt()
	}
	switch payload := body.(type) {
	case transcript.UserMessageBody:
		out.Input = presentInput(payload.Content)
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
		if payload.Approval != nil {
			out.ApprovalDecision = approvalVerdicts.mustWire(payload.Approval.Decision)
		}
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
		out[i] = protocol.ContentBlock{InputBlock: presentInputBlock(block), Citations: block.Citations}
	}
	return out
}

func presentItemStart(item runs.ItemStart) protocol.Item {
	identity := item.Identity()
	out := protocol.Item{ItemFields: protocol.ItemFields{
		ID: identity.ItemID.String(), RunID: identity.RunID.String(), Status: protocol.ItemStatusRunning,
		Type: itemKinds.mustWire(item.Kind()),
	}}
	call, ok := item.ToolCall()
	if !ok {
		out.CreatedAt = identity.OccurredAt
		return out
	}
	tool := presentTool(call.Invocation)
	out.StartedAt, out.Tool, out.SafetyClass = identity.OccurredAt, &tool, safetyClasses.mustWire(call.SafetyClass)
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

func presentTool(invocation transcript.ToolInvocation) protocol.ToolInvocation {
	name := builtincontract.Name(invocation.Name)
	return protocol.ToolInvocation{
		RecordedToolInvocation: recordedTool(invocation),
		Category:               name.Category(), ResultShape: name.ResultShape(),
	}
}

func recordedTool(invocation transcript.ToolInvocation) protocol.RecordedToolInvocation {
	var result jsontext.Value
	if invocation.Result != nil {
		result = jsontext.Value(invocation.Result.Canonical())
	}
	rejected, _ := invocation.Input.Rejected()
	return protocol.RecordedToolInvocation{
		Name: invocation.Name, Title: invocation.Title, Source: recordedSource(invocation.Source),
		ArgumentsText: rejected, Arguments: invocation.Input.Arguments().Map(), Result: result,
	}
}

func presentDelta(delta runs.ItemDelta) protocol.ItemDelta {
	switch delta := delta.(type) {
	case runs.ContentItemDelta:
		return protocol.ItemDelta{Type: protocol.DeltaContent, Text: delta.Text()}
	case runs.ReasoningItemDelta:
		return protocol.ItemDelta{Type: protocol.DeltaReasoning, Text: delta.Text()}
	case runs.ToolArgumentsItemDelta:
		return protocol.ItemDelta{Type: protocol.DeltaToolArguments, ArgumentsTextDelta: delta.Text()}
	case runs.ToolOutputItemDelta:
		return protocol.ItemDelta{Type: protocol.DeltaToolOutput, Text: delta.Text()}
	default:
		panic("delivery: unknown Item delta variant")
	}
}

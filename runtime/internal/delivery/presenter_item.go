package delivery

import (
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"
)

func presentItem(item transcript.Item) protocol.Item {
	body := item.Body()
	out := presentRecordedItem(item, body)
	if call, ok := body.(transcript.ToolCallBody); ok {
		addToolPresentation(out.Tool)
		out.Error = presentToolFailure(call.Failure)
	}
	return out
}

func presentRecordedItem(item transcript.Item, body transcript.Body) protocol.Item {
	out := protocol.Item{
		ID: item.ID().String(), RunID: item.RunID().String(), Status: presentItemStatus(item.Status()),
		Type: itemKinds.mustWire(item.Kind()),
	}
	if _, isToolCall := body.(transcript.ToolCallBody); !isToolCall {
		out.CreatedAt = item.OccurredAt()
	}
	switch payload := body.(type) {
	case transcript.UserMessageBody:
		out.Input = presentInput(payload.Content)
		out.InputOrigin = protocol.UserInputOrigin(payload.Origin)
	case transcript.AgentMessageBody:
		out.Phase = presentMessagePhase(payload.Phase)
		out.Content = presentContents(payload.Content)
	case transcript.ReasoningBody:
		out.Text, out.Redacted = payload.Text, payload.Redacted
	case transcript.QuestionBody:
		question := presentQuestion(payload.Question)
		out.Question = &question
	case transcript.CompactionBody:
		out.Summary, out.DroppedMessages = payload.Summary, payload.DroppedMessages
	case transcript.ToolCallBody:
		out.Tool = new(recordedTool(payload.Invocation))
		out.SafetyClass = presentSafetyClass(payload.SafetyClass)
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

func presentMessagePhase(phase transcript.MessagePhase) protocol.MessagePhase {
	switch phase {
	case transcript.MessageCommentary:
		return protocol.MessagePhaseCommentary
	case transcript.MessageFinalAnswer:
		return protocol.MessagePhaseFinalAnswer
	default:
		panic("delivery: unknown transcript message phase")
	}
}

func presentItemStart(item runs.ItemStart) protocol.Item {
	identity := item.Identity()
	out := protocol.Item{
		ID: identity.ItemID.String(), RunID: identity.RunID.String(), Status: protocol.ItemStatusRunning,
		Type: itemKinds.mustWire(item.Kind()),
	}
	call, ok := item.ToolCall()
	if !ok {
		out.CreatedAt = identity.OccurredAt
		return out
	}
	tool := presentTool(call.Invocation)
	out.StartedAt, out.Tool, out.SafetyClass = identity.OccurredAt, &tool, presentSafetyClass(call.SafetyClass)
	return out
}

func presentItemStatus(status transcript.ItemStatus) protocol.ItemStatus {
	switch status {
	case transcript.ItemRunning:
		return protocol.ItemStatusRunning
	case transcript.ItemCompleted:
		return protocol.ItemStatusCompleted
	case transcript.ItemIncomplete:
		return protocol.ItemStatusIncomplete
	default:
		panic("delivery: unknown transcript item status")
	}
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
		var kind protocol.QuestionFieldType
		switch field.Kind {
		case questioncontract.Text:
			kind = protocol.QuestionFieldText
		case questioncontract.Choice:
			kind = protocol.QuestionFieldChoice
		default:
			panic("delivery: unknown transcript question-field kind")
		}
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
			Prompt: field.Prompt, Header: field.Header, Type: kind,
			Options: options, Multiple: field.Multiple, AllowCustom: field.AllowCustom,
		}
	}
	return protocol.Question{Fields: fields, Answers: transcript.CloneAnswers(question.Answers)}
}

func presentTool(invocation transcript.ToolInvocation) protocol.ToolInvocation {
	tool := recordedTool(invocation)
	addToolPresentation(&tool)
	return tool
}

func addToolPresentation(tool *protocol.ToolInvocation) {
	name := builtincontract.Name(tool.Name)
	tool.Category, tool.ResultShape = name.Category(), name.ResultShape()
}

func recordedTool(invocation transcript.ToolInvocation) protocol.ToolInvocation {
	var result any
	if invocation.Result != nil {
		result = invocation.Result.Any()
	}
	rejected, _ := invocation.Input.Rejected()
	return protocol.ToolInvocation{
		Name: invocation.Name, Source: recordedSource(invocation.Source),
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

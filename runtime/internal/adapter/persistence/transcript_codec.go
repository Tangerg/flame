package persistence

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/question"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var itemPayload = sqljson.New[transcriptItemPayload]("payload")

type transcriptItemPayload struct {
	Decision               transcript.DecisionStamp   `json:"decision,omitzero"`
	Status                 transcript.ItemStatus      `json:"status"`
	FinishedAt             *int64                     `json:"finishedAt,omitzero"`
	ExecutionDurationNanos *int64                     `json:"executionDurationNanos,omitzero"`
	Kind                   transcript.ItemKind        `json:"kind"`
	InputOrigin            transcript.UserInputOrigin `json:"inputOrigin,omitempty"`
	Phase                  transcript.MessagePhase    `json:"phase,omitempty"`
	Content                []transcript.ContentBlock  `json:"content,omitempty"`
	Text                   string                     `json:"text,omitempty"`
	Redacted               bool                       `json:"redacted,omitzero"`
	Question               *questionPayload           `json:"question,omitzero"`
	Tool                   *toolInvocationPayload     `json:"tool,omitzero"`
	Approval               *approval.Resolution       `json:"approval,omitzero"`
	Failure                *toolFailurePayload        `json:"failure,omitzero"`
	AcknowledgedAt         *int64                     `json:"acknowledgedAt,omitzero"`
	Compaction             *conversation.Compaction   `json:"compaction,omitzero"`
}

type questionPayload struct {
	Review  *plan.Review     `json:"review,omitzero"`
	Fields  []question.Field `json:"fields,omitzero"`
	Answers []question.Value `json:"answers,omitzero"`
}

type toolInvocationPayload struct {
	Identity      tool.Identity   `json:"identity,omitzero"`
	ArgumentsText string          `json:"argumentsText,omitempty"`
	Name          string          `json:"name"`
	Title         string          `json:"title,omitempty"`
	Arguments     *tool.Arguments `json:"arguments,omitzero"`
	Result        jsontext.Value  `json:"result,omitzero"`
}

type toolFailurePayload struct {
	Kind   tool.FailureKind `json:"kind"`
	Detail string           `json:"detail,omitempty"`
}

func newTranscriptItemPayload(item transcript.Item) (transcriptItemPayload, error) {
	payload := transcriptItemPayload{Decision: item.Decision(), Status: item.Status(), Kind: item.Kind()}
	switch variant := item.Body().(type) {
	case transcript.UserMessageBody:
		payload.InputOrigin = variant.Origin
		payload.Content = variant.Content
	case transcript.AgentMessageBody:
		payload.Phase, payload.Content = variant.Phase, variant.Content
	case transcript.ReasoningBody:
		payload.Text, payload.Redacted = variant.Text, variant.Redacted
	case transcript.QuestionBody:
		payload.Question = new(questionPayload(variant.Question))
	case transcript.CompactionBody:
		payload.Compaction = &variant.Compaction
	case transcript.ToolCallBody:
		payload.recordToolCall(variant)
	default:
		return transcriptItemPayload{}, fmt.Errorf("unknown item kind %q", item.Kind())
	}
	return payload, nil
}

func (payload *transcriptItemPayload) recordToolCall(call transcript.ToolCallBody) {
	payload.Tool, payload.Approval = new(newToolInvocationPayload(call.Invocation)), call.Approval
	if !call.FinishedAt.IsZero() {
		payload.FinishedAt = new(call.FinishedAt.UnixNano())
	}
	if call.ExecutionDuration != nil {
		payload.ExecutionDurationNanos = new(call.ExecutionDuration.Nanoseconds())
	}
	if call.Failure != nil {
		payload.Failure = &toolFailurePayload{Kind: call.Failure.Kind, Detail: call.Failure.Detail}
	}
	if !call.AcknowledgedAt.IsZero() {
		payload.AcknowledgedAt = new(call.AcknowledgedAt.UnixNano())
	}
}

func (payload transcriptItemPayload) snapshot() (transcript.ItemSnapshot, error) {
	if !payload.Status.Valid() {
		return transcript.ItemSnapshot{}, fmt.Errorf("unknown item status %q", payload.Status)
	}
	snapshot := transcript.ItemSnapshot{Decision: payload.Decision, Status: payload.Status}
	switch payload.Kind {
	case transcript.UserMessage:
		snapshot.Body = transcript.UserMessageBody{Origin: payload.InputOrigin, Content: payload.Content}
	case transcript.AgentMessage:
		snapshot.Body = transcript.AgentMessageBody{Phase: payload.Phase, Content: payload.Content}
	case transcript.Reasoning:
		snapshot.Body = transcript.ReasoningBody{Text: payload.Text, Redacted: payload.Redacted}
	case transcript.QuestionItem:
		if payload.Question == nil {
			return transcript.ItemSnapshot{}, errors.New("question item has no prompt")
		}
		snapshot.Body = transcript.QuestionBody{Question: transcript.Question(*payload.Question)}
	case transcript.Compaction:
		if payload.Compaction == nil {
			return transcript.ItemSnapshot{}, errors.New("compaction item has no summary")
		}
		snapshot.Body = transcript.CompactionBody{Compaction: *payload.Compaction}
	case transcript.ToolCall:
		call, err := payload.toolCall()
		if err != nil {
			return transcript.ItemSnapshot{}, err
		}
		snapshot.Body = call
	default:
		return transcript.ItemSnapshot{}, fmt.Errorf("unknown item kind %q", payload.Kind)
	}
	return snapshot, nil
}

func (payload transcriptItemPayload) toolCall() (transcript.ToolCallBody, error) {
	if payload.Tool == nil {
		return transcript.ToolCallBody{}, errors.New("tool call item has no invocation")
	}
	invocation, err := payload.Tool.invocation()
	if err != nil {
		return transcript.ToolCallBody{}, err
	}
	call := transcript.ToolCallBody{Invocation: invocation, Approval: payload.Approval}
	if payload.FinishedAt != nil {
		call.FinishedAt = time.Unix(0, *payload.FinishedAt).UTC()
	}
	if payload.ExecutionDurationNanos != nil {
		call.ExecutionDuration = new(time.Duration(*payload.ExecutionDurationNanos))
	}
	if payload.Failure != nil {
		call.Failure = &tool.Failure{Kind: payload.Failure.Kind, Detail: payload.Failure.Detail}
	}
	if payload.AcknowledgedAt != nil {
		call.AcknowledgedAt = time.Unix(0, *payload.AcknowledgedAt).UTC()
	}
	return call, nil
}

func newToolInvocationPayload(invocation transcript.ToolInvocation) toolInvocationPayload {
	payload := toolInvocationPayload{Identity: invocation.Tool, Name: invocation.Name, Title: invocation.Title}
	if rejected, ok := invocation.Input.Rejected(); ok {
		payload.ArgumentsText = rejected
	} else {
		payload.Arguments = new(invocation.Input.Arguments())
	}
	if invocation.Result != nil {
		payload.Result = jsontext.Value(invocation.Result.Canonical())
	}
	return payload
}

func (payload toolInvocationPayload) invocation() (transcript.ToolInvocation, error) {
	invocation := transcript.ToolInvocation{Tool: payload.Identity, Name: payload.Name, Title: payload.Title}
	switch {
	case payload.Arguments != nil && payload.ArgumentsText == "":
		invocation.Input = transcript.AdmittedInput(*payload.Arguments)
	case payload.Arguments == nil && payload.ArgumentsText != "":
		invocation.Input = transcript.RejectedInput(payload.ArgumentsText)
	default:
		return transcript.ToolInvocation{}, errors.New("tool invocation requires either arguments or rejected arguments text")
	}
	if len(payload.Result) > 0 {
		result, err := tool.ParseResult(payload.Result)
		if err != nil {
			return transcript.ToolInvocation{}, fmt.Errorf("tool result: %w", err)
		}
		invocation.Result = &result
	}
	return invocation, nil
}

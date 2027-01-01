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
	Decision               transcript.DecisionStamp  `json:"decision,omitzero"`
	Status                 transcript.ItemStatus     `json:"status"`
	FinishedAt             *int64                    `json:"finishedAt,omitzero"`
	ExecutionDurationNanos *int64                    `json:"executionDurationNanos,omitzero"`
	Kind                   transcript.ItemKind       `json:"kind"`
	Phase                  transcript.MessagePhase   `json:"phase,omitempty"`
	Content                []transcript.ContentBlock `json:"content,omitempty"`
	Text                   string                    `json:"text,omitempty"`
	Redacted               bool                      `json:"redacted,omitzero"`
	Question               *questionPayload          `json:"question,omitzero"`
	Tool                   *toolInvocationPayload    `json:"tool,omitzero"`
	Approval               *approval.Resolution      `json:"approval,omitzero"`
	Failure                *toolFailurePayload       `json:"failure,omitzero"`
	AcknowledgedAt         *int64                    `json:"acknowledgedAt,omitzero"`
	Compaction             *conversation.Compaction  `json:"compaction,omitzero"`
}

type questionPayload struct {
	Review   *plan.Review     `json:"review,omitzero"`
	Asker    *question.Asker  `json:"asker,omitzero"`
	Fields   []question.Field `json:"fields,omitzero"`
	Answers  []question.Value `json:"answers,omitzero"`
	Declined bool             `json:"declined,omitzero"`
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
	if item.Kind() == transcript.UserMessage {
		return payload, nil
	}
	switch variant := item.Body().(type) {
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

func (p *transcriptItemPayload) recordToolCall(call transcript.ToolCallBody) {
	p.Tool, p.Approval = new(newToolInvocationPayload(call.Invocation)), call.Approval
	if !call.FinishedAt.IsZero() {
		p.FinishedAt = new(call.FinishedAt.UnixNano())
	}
	if call.ExecutionDuration != nil {
		p.ExecutionDurationNanos = new(call.ExecutionDuration.Nanoseconds())
	}
	if call.Failure != nil {
		p.Failure = &toolFailurePayload{Kind: call.Failure.Kind, Detail: call.Failure.Detail}
	}
	if !call.AcknowledgedAt.IsZero() {
		p.AcknowledgedAt = new(call.AcknowledgedAt.UnixNano())
	}
}

func (s *storedTranscriptRow) decodePayload() (transcript.ItemSnapshot, error) {
	p := &s.Payload
	if !p.Status.Valid() {
		return transcript.ItemSnapshot{}, fmt.Errorf("unknown item status %q", p.Status)
	}
	snapshot := transcript.ItemSnapshot{Decision: p.Decision, Status: p.Status}
	switch p.Kind {
	case transcript.UserMessage:
		if s.inputBlocks == nil {
			return transcript.ItemSnapshot{}, errors.New("user item has no input admission")
		}
		snapshot.Body = transcript.UserMessageBody{Origin: s.inputOrigin, Content: *s.inputBlocks}
	case transcript.AgentMessage:
		snapshot.Body = transcript.AgentMessageBody{Phase: p.Phase, Content: p.Content}
	case transcript.Reasoning:
		snapshot.Body = transcript.ReasoningBody{Text: p.Text, Redacted: p.Redacted}
	case transcript.QuestionItem:
		if p.Question == nil {
			return transcript.ItemSnapshot{}, errors.New("question item has no prompt")
		}
		snapshot.Body = transcript.QuestionBody{Question: transcript.Question(*p.Question)}
	case transcript.Compaction:
		if p.Compaction == nil {
			return transcript.ItemSnapshot{}, errors.New("compaction item has no summary")
		}
		snapshot.Body = transcript.CompactionBody{Compaction: *p.Compaction}
	case transcript.ToolCall:
		call, err := p.toolCall()
		if err != nil {
			return transcript.ItemSnapshot{}, err
		}
		snapshot.Body = call
	default:
		return transcript.ItemSnapshot{}, fmt.Errorf("unknown item kind %q", p.Kind)
	}
	return snapshot, nil
}

func (p transcriptItemPayload) toolCall() (transcript.ToolCallBody, error) {
	if p.Tool == nil {
		return transcript.ToolCallBody{}, errors.New("tool call item has no invocation")
	}
	invocation, err := p.Tool.invocation()
	if err != nil {
		return transcript.ToolCallBody{}, err
	}
	call := transcript.ToolCallBody{Invocation: invocation, Approval: p.Approval}
	if p.FinishedAt != nil {
		call.FinishedAt = time.Unix(0, *p.FinishedAt).UTC()
	}
	if p.ExecutionDurationNanos != nil {
		call.ExecutionDuration = new(time.Duration(*p.ExecutionDurationNanos))
	}
	if p.Failure != nil {
		call.Failure = &tool.Failure{Kind: p.Failure.Kind, Detail: p.Failure.Detail}
	}
	if p.AcknowledgedAt != nil {
		call.AcknowledgedAt = time.Unix(0, *p.AcknowledgedAt).UTC()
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

func (p toolInvocationPayload) invocation() (transcript.ToolInvocation, error) {
	invocation := transcript.ToolInvocation{Tool: p.Identity, Name: p.Name, Title: p.Title}
	switch {
	case p.Arguments != nil && p.ArgumentsText == "":
		invocation.Input = transcript.AdmittedInput(*p.Arguments)
	case p.Arguments == nil && p.ArgumentsText != "":
		invocation.Input = transcript.RejectedInput(p.ArgumentsText)
	default:
		return transcript.ToolInvocation{}, errors.New("tool invocation requires either arguments or rejected arguments text")
	}
	if len(p.Result) > 0 {
		result, err := tool.ParseResult(p.Result)
		if err != nil {
			return transcript.ToolInvocation{}, fmt.Errorf("tool result: %w", err)
		}
		invocation.Result = &result
	}
	return invocation, nil
}

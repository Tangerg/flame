package persistence

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence/transcriptjson"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

type transcriptItemPayload struct {
	Decision               transcript.DecisionStamp   `json:"decision,omitzero"`
	Status                 transcript.ItemStatus      `json:"status"`
	FinishedAt             *int64                     `json:"finishedAt,omitzero"`
	ExecutionDurationNanos *int64                     `json:"executionDurationNanos,omitzero"`
	Kind                   transcript.ItemKind        `json:"kind"`
	InputOrigin            transcript.UserInputOrigin `json:"inputOrigin,omitempty"`
	Phase                  transcript.MessagePhase    `json:"phase,omitempty"`
	Content                transcriptjson.Message     `json:"content,omitempty"`
	Text                   string                     `json:"text,omitempty"`
	Redacted               bool                       `json:"redacted,omitzero"`
	Question               *questionPayload           `json:"question,omitzero"`
	Tool                   *toolInvocationPayload     `json:"tool,omitzero"`
	Approval               *transcriptjson.Approval   `json:"approval,omitzero"`
	Failure                *toolFailurePayload        `json:"failure,omitzero"`
	AcknowledgedAt         *int64                     `json:"acknowledgedAt,omitzero"`
	Summary                string                     `json:"summary,omitempty"`
	DroppedMessages        int                        `json:"droppedMessages,omitzero"`
}

type questionPayload struct {
	Review  *plan.Review                  `json:"review,omitzero"`
	Fields  transcriptjson.QuestionFields `json:"fields"`
	Answers [][]string                    `json:"answers,omitempty"`
}

type toolInvocationPayload struct {
	SourceFingerprint framevalue.Digest `json:"sourceFingerprint,omitzero"`
	Source            tool.Ref          `json:"source,omitzero"`
	ArgumentsText     string            `json:"argumentsText,omitempty"`
	Name              string            `json:"name"`
	Title             string            `json:"title,omitempty"`
	Arguments         *tool.Arguments   `json:"arguments,omitzero"`
	Result            jsontext.Value    `json:"result,omitzero"`
}

type toolFailurePayload struct {
	Kind   tool.FailureKind `json:"kind"`
	Detail string           `json:"detail,omitempty"`
	DocURL string           `json:"docUrl,omitempty"`
}

func encodeTranscriptItem(item transcript.Item) ([]byte, error) {
	payload := transcriptItemPayload{Decision: item.Decision(), Status: item.Status(), Kind: item.Kind()}
	switch variant := item.Body().(type) {
	case transcript.UserMessageBody:
		payload.InputOrigin = variant.Origin
		payload.Content = transcriptjson.CaptureMessage(variant.Content)
	case transcript.AgentMessageBody:
		payload.Phase, payload.Content = variant.Phase, transcriptjson.CaptureMessage(variant.Content)
	case transcript.ReasoningBody:
		payload.Text, payload.Redacted = variant.Text, variant.Redacted
	case transcript.QuestionBody:
		payload.Question = &questionPayload{Review: variant.Question.Review, Fields: transcriptjson.CaptureFields(variant.Question.Fields), Answers: variant.Question.Answers}
	case transcript.CompactionBody:
		payload.Summary, payload.DroppedMessages = variant.Summary, variant.DroppedMessages
	case transcript.ToolCallBody:
		if err := encodeToolCall(&payload, variant); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unknown item kind %q", item.Kind())
	}
	return encodeStoredJSON(payload)
}

func encodeToolCall(payload *transcriptItemPayload, call transcript.ToolCallBody) error {
	invocation := encodeToolInvocationPayload(call.Invocation)
	payload.Tool = &invocation
	if call.Approval != nil {
		payload.Approval = new(transcriptjson.CaptureApproval(*call.Approval))
	}
	if !call.FinishedAt.IsZero() {
		payload.FinishedAt = new(call.FinishedAt.UnixNano())
	}
	if call.ExecutionDuration != nil {
		payload.ExecutionDurationNanos = new(call.ExecutionDuration.Nanoseconds())
	}
	if call.Failure != nil {
		encoded, err := encodeToolFailurePayload(*call.Failure)
		if err != nil {
			return err
		}
		payload.Failure = &encoded
	}
	if !call.AcknowledgedAt.IsZero() {
		payload.AcknowledgedAt = new(call.AcknowledgedAt.UnixNano())
	}
	return nil
}

func decodeTranscriptItem(data []byte) (transcript.ItemSnapshot, error) {
	var payload transcriptItemPayload
	if err := decodeStoredJSON(data, &payload); err != nil {
		return transcript.ItemSnapshot{}, err
	}
	if !payload.Status.Valid() {
		return transcript.ItemSnapshot{}, fmt.Errorf("unknown item status %q", payload.Status)
	}
	snapshot := transcript.ItemSnapshot{Decision: payload.Decision, Status: payload.Status}
	switch payload.Kind {
	case transcript.UserMessage:
		snapshot.Body = transcript.UserMessageBody{Origin: payload.InputOrigin, Content: payload.Content.Blocks()}
	case transcript.AgentMessage:
		snapshot.Body = transcript.AgentMessageBody{Phase: payload.Phase, Content: payload.Content.Blocks()}
	case transcript.Reasoning:
		snapshot.Body = transcript.ReasoningBody{Text: payload.Text, Redacted: payload.Redacted}
	case transcript.QuestionItem:
		if payload.Question == nil {
			return transcript.ItemSnapshot{}, errors.New("question item has no prompt")
		}
		snapshot.Body = transcript.QuestionBody{Question: transcript.Question{
			Review: payload.Question.Review, Fields: payload.Question.Fields.Decode(), Answers: payload.Question.Answers,
		}}
	case transcript.Compaction:
		snapshot.Body = transcript.CompactionBody{Summary: payload.Summary, DroppedMessages: payload.DroppedMessages}
	case transcript.ToolCall:
		call, err := decodeToolCall(payload)
		if err != nil {
			return transcript.ItemSnapshot{}, err
		}
		snapshot.Body = call
	default:
		return transcript.ItemSnapshot{}, fmt.Errorf("unknown item kind %q", payload.Kind)
	}
	return snapshot, nil
}

func decodeToolCall(payload transcriptItemPayload) (transcript.ToolCallBody, error) {
	if payload.Tool == nil {
		return transcript.ToolCallBody{}, errors.New("tool call item has no invocation")
	}
	invocation, err := decodeToolInvocationPayload(*payload.Tool)
	if err != nil {
		return transcript.ToolCallBody{}, err
	}
	call := transcript.ToolCallBody{Invocation: invocation}
	if payload.Approval != nil {
		resolution, err := payload.Approval.Resolution()
		if err != nil {
			return transcript.ToolCallBody{}, fmt.Errorf("tool approval: %w", err)
		}
		call.Approval = &resolution
	}
	if payload.FinishedAt != nil {
		call.FinishedAt = time.Unix(0, *payload.FinishedAt).UTC()
	}
	if payload.ExecutionDurationNanos != nil {
		call.ExecutionDuration = new(time.Duration(*payload.ExecutionDurationNanos))
	}
	if payload.Failure != nil {
		failure, err := decodeToolFailurePayload(*payload.Failure)
		if err != nil {
			return transcript.ToolCallBody{}, err
		}
		call.Failure = &failure
	}
	if payload.AcknowledgedAt != nil {
		call.AcknowledgedAt = time.Unix(0, *payload.AcknowledgedAt).UTC()
	}
	return call, nil
}

func encodeToolInvocationPayload(invocation transcript.ToolInvocation) toolInvocationPayload {
	payload := toolInvocationPayload{Name: invocation.Name, Title: invocation.Title, Source: invocation.Source, SourceFingerprint: invocation.SourceFingerprint}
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

func decodeToolInvocationPayload(payload toolInvocationPayload) (transcript.ToolInvocation, error) {
	invocation := transcript.ToolInvocation{Name: payload.Name, Title: payload.Title, Source: payload.Source, SourceFingerprint: payload.SourceFingerprint}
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

func encodeToolFailurePayload(failure tool.Failure) (toolFailurePayload, error) {
	if !failure.Kind.Valid() {
		return toolFailurePayload{}, fmt.Errorf("unknown Tool failure kind %q", failure.Kind)
	}
	return toolFailurePayload{
		Kind: failure.Kind, Detail: failure.Detail, DocURL: failure.DocURL,
	}, nil
}

func decodeToolFailurePayload(payload toolFailurePayload) (tool.Failure, error) {
	if !payload.Kind.Valid() {
		return tool.Failure{}, fmt.Errorf("unknown Tool failure kind %q", payload.Kind)
	}
	return tool.Failure{
		Kind: payload.Kind, Detail: payload.Detail, DocURL: payload.DocURL,
	}, nil
}

package persistence

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence/transcriptjson"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"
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
	SafetyClass            tool.SafetyClass           `json:"safetyClass,omitempty"`
	ApprovalDecision       approval.Decision          `json:"approvalDecision,omitempty"`
	EditedArguments        string                     `json:"editedArguments,omitempty"`
	DenialReason           string                     `json:"denialReason,omitempty"`
	RememberScope          approval.Scope             `json:"rememberScope,omitempty"`
	Failure                *toolFailurePayload        `json:"failure,omitzero"`
	Summary                string                     `json:"summary,omitempty"`
	DroppedMessages        int                        `json:"droppedMessages,omitzero"`
}

type questionPayload struct {
	Review  *plan.Review           `json:"review,omitzero"`
	Fields  []questionFieldPayload `json:"fields"`
	Answers [][]string             `json:"answers,omitempty"`
}

type questionFieldPayload struct {
	Prompt      string                  `json:"prompt"`
	Header      string                  `json:"header,omitempty"`
	Kind        questioncontract.Kind   `json:"kind"`
	Options     []questionOptionPayload `json:"options,omitempty"`
	Multiple    bool                    `json:"multiple,omitzero"`
	AllowCustom bool                    `json:"allowCustom,omitzero"`
}

type questionOptionPayload struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Preview     string `json:"preview,omitempty"`
}

type toolInvocationPayload struct {
	SourceFingerprint framevalue.Digest `json:"sourceFingerprint,omitzero"`
	Source            tool.Ref          `json:"source,omitzero"`
	ArgumentsText     string            `json:"argumentsText,omitempty"`
	Name              string            `json:"name"`
	Title             string            `json:"title,omitempty"`
	Arguments         jsontext.Value    `json:"arguments"`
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
		encoded, err := encodeQuestionPayload(variant.Question)
		if err != nil {
			return nil, err
		}
		payload.Question = &encoded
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
	payload.SafetyClass = call.SafetyClass
	if call.Approval != nil {
		payload.ApprovalDecision = call.Approval.Decision
		payload.EditedArguments = call.Approval.EditedArguments
		payload.DenialReason = call.Approval.Reason
		payload.RememberScope = call.Approval.RememberScope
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
		question, err := decodeQuestionPayload(*payload.Question)
		if err != nil {
			return transcript.ItemSnapshot{}, err
		}
		snapshot.Body = transcript.QuestionBody{Question: question}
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
	call := transcript.ToolCallBody{Invocation: invocation, SafetyClass: payload.SafetyClass}
	if payload.ApprovalDecision != "" {
		call.Approval = &approval.Resolution{
			Decision: payload.ApprovalDecision, EditedArguments: payload.EditedArguments,
			Reason: payload.DenialReason, RememberScope: payload.RememberScope,
		}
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
	return call, nil
}

func encodeQuestionPayload(question transcript.Question) (questionPayload, error) {
	encoded := questionPayload{
		Review:  question.Review,
		Fields:  make([]questionFieldPayload, len(question.Fields)),
		Answers: transcript.CloneAnswers(question.Answers),
	}
	for index, field := range question.Fields {
		if !field.Kind.Valid() {
			return questionPayload{}, fmt.Errorf("question field %d has unknown kind %q", index, field.Kind)
		}
		encodedField := questionFieldPayload{
			Prompt: field.Prompt, Header: field.Header, Kind: field.Kind,
			Multiple: field.Multiple, AllowCustom: field.AllowCustom,
		}
		if len(field.Options) > 0 {
			encodedField.Options = make([]questionOptionPayload, len(field.Options))
			for optionIndex, option := range field.Options {
				encodedField.Options[optionIndex] = questionOptionPayload{
					Label: option.Label, Description: option.Description, Preview: option.Preview,
				}
			}
		}
		encoded.Fields[index] = encodedField
	}
	return encoded, nil
}

func decodeQuestionPayload(payload questionPayload) (transcript.Question, error) {
	question := transcript.Question{
		Review:  payload.Review,
		Fields:  make([]transcript.QuestionField, len(payload.Fields)),
		Answers: transcript.CloneAnswers(payload.Answers),
	}
	for index, field := range payload.Fields {
		if !field.Kind.Valid() {
			return transcript.Question{}, fmt.Errorf("question field %d has unknown kind %q", index, field.Kind)
		}
		decoded := transcript.QuestionField{
			Prompt: field.Prompt, Header: field.Header, Kind: field.Kind,
			Multiple: field.Multiple, AllowCustom: field.AllowCustom,
		}
		if len(field.Options) > 0 {
			decoded.Options = make([]transcript.QuestionOption, len(field.Options))
			for optionIndex, option := range field.Options {
				decoded.Options[optionIndex] = transcript.QuestionOption{
					Label: option.Label, Description: option.Description, Preview: option.Preview,
				}
			}
		}
		question.Fields[index] = decoded
	}
	return question, nil
}

func encodeToolInvocationPayload(invocation transcript.ToolInvocation) toolInvocationPayload {
	rejected, _ := invocation.Input.Rejected()
	payload := toolInvocationPayload{
		Name: invocation.Name, Title: invocation.Title, Source: invocation.Source, SourceFingerprint: invocation.SourceFingerprint, ArgumentsText: rejected, Arguments: jsontext.Value(invocation.Input.Arguments().Canonical()),
	}
	if invocation.Result != nil {
		payload.Result = jsontext.Value(invocation.Result.Canonical())
	}
	return payload
}

func decodeToolInvocationPayload(payload toolInvocationPayload) (transcript.ToolInvocation, error) {
	arguments, err := tool.ParseArguments(string(payload.Arguments))
	if err != nil {
		return transcript.ToolInvocation{}, fmt.Errorf("tool arguments: %w", err)
	}
	invocation := transcript.ToolInvocation{Name: payload.Name, Title: payload.Title, Source: payload.Source, SourceFingerprint: payload.SourceFingerprint, Input: transcript.AdmittedInput(arguments)}
	if payload.ArgumentsText != "" {
		if !arguments.Equal(tool.Arguments{}) {
			return transcript.ToolInvocation{}, errors.New("tool arguments must be empty beside rejected arguments text")
		}
		invocation.Input = transcript.RejectedInput(payload.ArgumentsText)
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

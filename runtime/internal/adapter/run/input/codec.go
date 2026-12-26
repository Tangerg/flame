package input

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence/transcriptjson"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/question"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func encodePrompt(prompt runs.Interrupt) (jsontext.Value, error) {
	encoded, err := scoperun.EncodePayload(promptWireFrom(prompt))
	if err != nil {
		return nil, fmt.Errorf("run input codec: encode prompt: %w", err)
	}
	return encoded.JSON(), nil
}

func DecodePrompt(raw []byte) (runs.Interrupt, error) {
	wire, err := decode[interruptWire](raw)
	if err != nil {
		return nil, fmt.Errorf("run input codec: decode interrupt: %w", err)
	}
	interrupt, err := wire.interrupt()
	if err != nil {
		return nil, fmt.Errorf("run input codec: decode interrupt: %w", err)
	}
	if err := interrupt.Validate(); err != nil {
		return nil, err
	}
	return interrupt, nil
}

func decodeResolution(raw []byte) (run.InterruptResolution, error) {
	wire, err := decode[resolutionPayload](raw)
	if err != nil {
		return run.InterruptResolution{}, fmt.Errorf("run input codec: decode resolution: %w", err)
	}
	return wire.resolution()
}

func EncodeResolution(resolution run.InterruptResolution) (scoperun.Payload, error) {
	wire := resolutionPayload{}
	switch resolution.Type() {
	case run.InterruptQuestion:
		value := resolution.Question()
		wire.Question = &questionAnswerPayload{Values: value.Values(), Review: value.Review()}
	case run.InterruptApproval:
		wire.Approval = new(transcriptjson.CaptureApproval(*resolution.Approval()))
	default:
		return scoperun.Payload{}, errors.New("run input codec: answer is required")
	}
	encoded, err := scoperun.EncodePayload(wire)
	if err != nil {
		return scoperun.Payload{}, fmt.Errorf("run input codec: encode resolution: %w", err)
	}
	return encoded, nil
}

func decode[T any](raw []byte) (T, error) {
	payload, err := scoperun.ParsePayload(raw)
	if err != nil {
		var zero T
		return zero, err
	}
	return payload.Decode[T]()
}

type interruptWire struct {
	Arguments *tool.Arguments     `json:"arguments"`
	Approval  *approvalPromptWire `json:"approval,omitzero"`
	Question  *questionPromptWire `json:"question,omitzero"`
}

type approvalPromptWire struct {
	Tool        tool.Identity        `json:"tool"`
	Name        string               `json:"name"`
	Title       string               `json:"title,omitempty"`
	InputSchema string               `json:"inputSchema"`
	CallID      string               `json:"callId"`
	Cause       approval.PromptCause `json:"cause"`
}

type questionPromptWire struct {
	Review   *plan.Review     `json:"review,omitzero"`
	ToolName string           `json:"toolName"`
	Fields   []question.Field `json:"fields,omitzero"`
}

func promptWireFrom(interrupt runs.Interrupt) interruptWire {
	_, args := interrupt.ToolCall()
	result := interruptWire{Arguments: &args}
	switch prompt := interrupt.(type) {
	case runs.ApprovalPrompt:
		result.Approval = &approvalPromptWire{
			Tool: prompt.Tool, Name: prompt.Name, Title: prompt.Title,
			InputSchema: prompt.InputSchema, CallID: prompt.CallID, Cause: prompt.Cause,
		}
	case runs.QuestionPrompt:
		result.Question = &questionPromptWire{Review: prompt.Review, ToolName: prompt.ToolName, Fields: prompt.Fields}
	}
	return result
}

func (i interruptWire) interrupt() (runs.Interrupt, error) {
	if i.Arguments == nil {
		return nil, errors.New("tool arguments are required")
	}
	switch {
	case i.Approval != nil && i.Question == nil:
		a := i.Approval
		return runs.ApprovalPrompt{
			Tool: a.Tool, Name: a.Name, Title: a.Title,
			InputSchema: a.InputSchema, CallID: a.CallID, Arguments: *i.Arguments, Cause: a.Cause,
		}, nil
	case i.Question != nil && i.Approval == nil:
		return runs.QuestionPrompt{Review: i.Question.Review, ToolName: i.Question.ToolName, Arguments: *i.Arguments, Fields: i.Question.Fields}, nil
	default:
		return nil, errors.New("exactly one prompt is required")
	}
}

type resolutionPayload struct {
	Question *questionAnswerPayload   `json:"question,omitempty" jsonschema:"oneof_required=question"`
	Approval *transcriptjson.Approval `json:"approval,omitempty" jsonschema:"oneof_required=approval"`
}

type questionAnswerPayload struct {
	Values []question.Value `json:"values,omitempty" jsonschema:"minItems=1,oneof_required=values"`
	Review *plan.Decision   `json:"review,omitempty" jsonschema:"oneof_required=review"`
}

func (r resolutionPayload) resolution() (run.InterruptResolution, error) {
	if (r.Question == nil) == (r.Approval == nil) {
		return run.InterruptResolution{}, errors.New("run input codec: exactly one answer kind is required")
	}
	if r.Question != nil {
		if r.Question.Review != nil {
			if r.Question.Values != nil {
				return run.InterruptResolution{}, errors.New("run input codec: review cannot include question values")
			}
			return run.NewPlanReviewAnswer(*r.Question.Review)
		}
		return run.NewQuestionAnswer(r.Question.Values)
	}
	answer, err := r.Approval.Resolution()
	if err != nil {
		return run.InterruptResolution{}, err
	}
	return run.NewApprovalAnswer(answer)
}

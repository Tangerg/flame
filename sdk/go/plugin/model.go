package plugin

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/extension"

	framecall "github.com/Tangerg/frame/sdk/go/call"

	"github.com/Tangerg/scope/core/chat"
)

type ModelResult struct {
	Response *chat.Response `json:"response,omitzero" jsonschema:"anyof_required=response"`
	Failure  *ModelFailure  `json:"failure,omitzero" jsonschema:"anyof_required=failure"`
}

type ModelFailure struct {
	Code    ModelFailureCode `json:"code"`
	Message string           `json:"message" jsonschema:"pattern=\\S"`
}

type ModelFailureCode string

const (
	ModelFailed           ModelFailureCode = "failed"
	ModelCanceled         ModelFailureCode = "canceled"
	ModelDeadlineExceeded ModelFailureCode = "deadline_exceeded"
)

func (ModelFailureCode) JSONSchemaEnum() []string {
	return []string{string(ModelFailed), string(ModelCanceled), string(ModelDeadlineExceeded)}
}

func (f *ModelFailure) Error() string { return fmt.Sprintf("model call %s: %s", f.Code, f.Message) }

func (f *ModelFailure) Is(target error) bool {
	return f.Code == ModelCanceled && target == context.Canceled || f.Code == ModelDeadlineExceeded && target == context.DeadlineExceeded
}

func modelCallContext(ctx context.Context, id string) (context.Context, error) {
	call := framecall.Invocation{ID: id, Origin: extension.Automatic, Target: framecall.Target{Scope: extension.ScopeCall, Reference: id}}
	if parent, found := framecall.InvocationFrom(ctx); found {
		if parent.ID == id && parent.Target == call.Target {
			return ctx, nil
		}
		call.Origin, call.Parent = parent.Origin, parent.ID
		if parent.ID == id {
			call.Parent = parent.Parent
		}
	}
	return framecall.WithInvocation(ctx, call)
}

func modelResult(response *chat.Response, err error) (ModelResult, error) {
	if response != nil {
		if validationErr := response.Validate(); validationErr != nil {
			return ModelResult{}, errors.Join(err, validationErr)
		}
	} else if err == nil {
		return ModelResult{}, errors.New("plugin: model returned no response")
	}
	result := ModelResult{Response: response.Clone()}
	if err != nil {
		code := ModelFailed
		if errors.Is(err, context.Canceled) {
			code = ModelCanceled
		} else if errors.Is(err, context.DeadlineExceeded) {
			code = ModelDeadlineExceeded
		}
		result.Failure = &ModelFailure{Code: code, Message: err.Error()}
	}
	return result, nil
}

func modelOutcome(result ModelResult) (*chat.Response, error) {
	if result.Response != nil {
		if err := result.Response.Validate(); err != nil {
			return nil, err
		}
	}
	if result.Failure != nil {
		return result.Response.Clone(), result.Failure
	}
	if result.Response == nil {
		return nil, errors.New("plugin: model acknowledgement has no outcome")
	}
	return result.Response.Clone(), nil
}

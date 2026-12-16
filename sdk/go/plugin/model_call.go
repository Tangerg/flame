package plugin

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"iter"

	framecall "github.com/Tangerg/frame/sdk/go/call"

	"github.com/Tangerg/flame/sdk/go/extension"

	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/core/chat"
)

type ModelCallBudget struct {
	MaxRequestBytes int64 `json:"maxRequestBytes" jsonschema:"minimum=1"`
	MaxOutputTokens int64 `json:"maxOutputTokens" jsonschema:"minimum=1"`
}

func (b ModelCallBudget) Admit(request *chat.Request) error {
	if b.MaxRequestBytes <= 0 || b.MaxOutputTokens <= 0 {
		return errors.New("model call: positive request/output budget is required")
	}
	if err := request.Validate(); err != nil {
		return err
	}
	if request.Options.MaxOutputTokens == nil || *request.Options.MaxOutputTokens <= 0 || *request.Options.MaxOutputTokens > b.MaxOutputTokens {
		return errors.New("model call: output exceeds the admitted budget")
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return err
	}
	if int64(len(encoded)) > b.MaxRequestBytes {
		return errors.New("model call: request exceeds the admitted budget")
	}
	return nil
}

type ModelCallRequest struct {
	Selection ModelSelection  `json:"selection"`
	Budget    ModelCallBudget `json:"budget"`
	Request   chat.Request    `json:"request"`
}

func (r ModelCallRequest) Validate() error {
	if err := r.Selection.Validate(); err != nil {
		return err
	}
	if err := r.Budget.Admit(&r.Request); err != nil {
		return err
	}
	if r.Request.Options.Model != "" && r.Request.Options.Model != r.Selection.Model {
		return errors.New("model call: request model differs from proposed selection")
	}
	if r.Request.Options.ReasoningEffort != "" && string(r.Request.Options.ReasoningEffort) != r.Selection.ReasoningEffort {
		return errors.New("model call: request reasoning differs from proposed selection")
	}
	return nil
}

var selectedModelMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ModelCallRequest, ModelResult], frame.MethodConfig{Name: "flame.model/selected-call.v1", Kind: frame.Command, Target: extension.ScopeCall, Description: "Perform one independently selected, budgeted and observed model exchange."})

func SelectedModelMethod() (frame.TypedMethod[ModelCallRequest, ModelResult], error) {
	return selectedModelMethod()
}

var selectedModelStreamMethod = plugincontract.DeclareMethod(frame.NewTypedStreamingMethod[ModelCallRequest, chat.ResponseDelta, ModelResult], frame.MethodConfig{Name: "flame.model/selected-stream.v1", Kind: frame.Command, Target: extension.ScopeCall, Description: "Consume one independently selected, budgeted and observed model stream."})

func SelectedModelStreamMethod() (frame.TypedStreamingMethod[ModelCallRequest, chat.ResponseDelta, ModelResult], error) {
	return selectedModelStreamMethod()
}

func CallSelectedModel(ctx context.Context, host frame.Service, id string, input ModelCallRequest) (*chat.Response, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}
	input.Request = *input.Request.Clone()
	method, err := SelectedModelMethod()
	if err != nil {
		return nil, err
	}
	result, err := method.Command(ctx, host, id, input)
	if err != nil {
		return nil, err
	}
	return modelOutcome(result)
}

func StreamSelectedModel(ctx context.Context, host frame.Service, id string, input ModelCallRequest, receive frame.Send[chat.ResponseDelta]) (*chat.Response, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}
	input.Request = *input.Request.Clone()
	method, err := SelectedModelStreamMethod()
	if err != nil {
		return nil, err
	}
	result, err := method.Command(ctx, host, id, input, receive)
	if err != nil {
		return nil, err
	}
	return modelOutcome(result)
}

func SelectedModelImplementation(call func(context.Context, string, ModelCallRequest) (*chat.Response, error)) (frame.Implementation, error) {
	if call == nil {
		return frame.Implementation{}, errors.New("plugin: selected model call owner is required")
	}
	method, err := SelectedModelMethod()
	if err != nil {
		return frame.Implementation{}, err
	}
	return method.ImplementCommand(func(ctx context.Context, id string, input ModelCallRequest) (ModelResult, error) {
		if err := input.Validate(); err != nil {
			return ModelResult{}, err
		}
		input.Request = *input.Request.Clone()
		ctx, err := selectedModelCallContext(ctx, id)
		if err != nil {
			return ModelResult{}, err
		}
		response, err := call(ctx, id, input)
		if refusal, known := frame.RefusalOf(err); known && response == nil {
			return ModelResult{}, refusal
		}
		return modelResult(response, err)
	})
}

func SelectedModelStreamImplementation(stream func(context.Context, string, ModelCallRequest) iter.Seq2[*chat.ResponseDelta, error]) (frame.Implementation, error) {
	if stream == nil {
		return frame.Implementation{}, errors.New("plugin: selected model stream owner is required")
	}
	method, err := SelectedModelStreamMethod()
	if err != nil {
		return frame.Implementation{}, err
	}
	return method.ImplementCommand(func(ctx context.Context, id string, input ModelCallRequest, send frame.Send[chat.ResponseDelta]) (ModelResult, error) {
		if err := input.Validate(); err != nil {
			return ModelResult{}, err
		}
		input.Request = *input.Request.Clone()
		ctx, err := selectedModelCallContext(ctx, id)
		if err != nil {
			return ModelResult{}, err
		}
		return ForwardModelStream(ctx, stream(ctx, id, input), send, modelResult)
	})
}

func selectedModelCallContext(ctx context.Context, id string) (context.Context, error) {
	parent, found := framecall.InvocationFrom(ctx)
	if !found {
		return nil, errors.New("plugin: selected model requires an owning invocation")
	}
	if parent.ID == id {
		return nil, errors.New("plugin: independent model invocation requires a distinct identity")
	}
	return modelCallContext(ctx, id)
}

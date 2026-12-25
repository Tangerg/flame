package plugin

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
	"github.com/google/uuid"
)

// HostModel lends a backend a model for its own work. Runtime routes, observes,
// admits and accounts each exchange as it does a conversation's. Without a
// selection the model the user chose for utility work answers.
type HostModel struct {
	Host      frame.Service
	Selection *ModelSelection
}

func (m HostModel) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	if request == nil {
		return nil, errors.New("host model: request is required")
	}
	input := GenerateRequest{Selection: m.Selection, Request: *request.Clone()}
	if err := input.Validate(); err != nil {
		return nil, err
	}
	method, err := GenerateMethod()
	if err != nil {
		return nil, err
	}
	result, err := method.Command(ctx, m.Host, uuid.NewString(), input)
	if err != nil {
		return nil, err
	}
	return modelOutcome(result)
}

type GenerateRequest struct {
	Selection *ModelSelection `json:"selection,omitzero"`
	Request   chat.Request    `json:"request"`
}

// Validate requires an output limit: work nobody watches must not inherit a
// provider's default.
func (r GenerateRequest) Validate() error {
	if r.Selection != nil {
		if err := r.Selection.Validate(); err != nil {
			return err
		}
	}
	if err := r.Request.Validate(); err != nil {
		return err
	}
	options := r.Request.Options
	if options.Model != "" || options.ReasoningEffort != "" {
		return errors.New("host model: only the selection names a model and its reasoning effort")
	}
	if options.MaxOutputTokens == nil || *options.MaxOutputTokens <= 0 {
		return errors.New("host model: a positive output limit is required")
	}
	return nil
}

var generateMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[GenerateRequest, ModelResult], frame.MethodConfig{
	Name: "flame.model/generate.v1", Kind: frame.Command, Target: extension.ScopeCall,
	Description: "Perform one model exchange for the plugin's own work, with the model it names or the user's utility model.",
})

func GenerateMethod() (frame.TypedMethod[GenerateRequest, ModelResult], error) {
	return generateMethod()
}

func GenerateImplementation(generate func(context.Context, GenerateRequest) (*chat.Response, error)) (frame.Implementation, error) {
	if generate == nil {
		return frame.Implementation{}, errors.New("host model: model owner is required")
	}
	method, err := GenerateMethod()
	if err != nil {
		return frame.Implementation{}, err
	}
	return method.ImplementCommand(func(ctx context.Context, id string, input GenerateRequest) (ModelResult, error) {
		if err := input.Validate(); err != nil {
			return ModelResult{}, err
		}
		ctx, err := ownModelCallContext(ctx, id)
		if err != nil {
			return ModelResult{}, err
		}
		response, err := generate(ctx, input)
		if refusal, known := frame.RefusalOf(err); known && response == nil {
			return ModelResult{}, refusal
		}
		return modelResult(response, err)
	})
}

// ownModelCallContext identifies a model exchange a backend starts itself. One
// that reused its caller's identity would pass for the call that made it.
func ownModelCallContext(ctx context.Context, id string) (context.Context, error) {
	parent, found := framecall.InvocationFrom(ctx)
	if !found {
		return nil, errors.New("host model: the owning invocation is required")
	}
	if parent.ID == id {
		return nil, errors.New("host model: a model exchange requires its own identity")
	}
	return modelCallContext(ctx, id)
}

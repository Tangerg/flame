package plugin

import (
	"context"
	"errors"
	"iter"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/scope/core/chat"
)

var modelStreamMethod = plugincontract.DeclareMethod(frame.NewTypedStreamingMethod[chat.Request, chat.ResponseDelta, ModelResult], frame.MethodConfig{
	Name: "flame.model/stream.v1", Kind: frame.Command, Target: extension.ScopeCall,
	Description: "Consume the captured model's canonical stream and final outcome.",
})

func ModelStreamMethod() (frame.TypedStreamingMethod[chat.Request, chat.ResponseDelta, ModelResult], error) {
	return modelStreamMethod()
}

func StreamModel(ctx context.Context, host frame.Service, id string, request *chat.Request, receive frame.Send[chat.ResponseDelta]) (*chat.Response, error) {
	if err := request.Validate(); err != nil {
		return nil, err
	}
	method, err := ModelStreamMethod()
	if err != nil {
		return nil, err
	}
	result, err := method.Command(ctx, host, id, *request.Clone(), receive)
	if err != nil {
		return nil, err
	}
	return modelOutcome(result)
}

func ModelStreamImplementation(stream func(context.Context, string, chat.Request) iter.Seq2[*chat.ResponseDelta, error]) (frame.Implementation, error) {
	if stream == nil {
		return frame.Implementation{}, errors.New("plugin: model stream owner is required")
	}
	method, err := ModelStreamMethod()
	if err != nil {
		return frame.Implementation{}, err
	}
	return method.ImplementCommand(func(ctx context.Context, id string, request chat.Request, send frame.Send[chat.ResponseDelta]) (ModelResult, error) {
		if err := request.Validate(); err != nil {
			return ModelResult{}, err
		}
		request = *request.Clone()
		ctx, err := modelCallContext(ctx, id)
		if err != nil {
			return ModelResult{}, err
		}
		return ForwardModelStream(ctx, stream(ctx, id, request), send, modelResult)
	})
}

// ForwardModelStream sends admitted deltas to a synchronous Frame sender.
// A rejected delivery must never settle a receipt. A model failure, however,
// can follow a complete generation and must preserve that evidence.
func ForwardModelStream[R any](ctx context.Context, source iter.Seq2[*chat.ResponseDelta, error], send frame.Send[chat.ResponseDelta], settle func(*chat.Response, error) (R, error)) (R, error) {
	var zero R
	if send == nil || settle == nil {
		return zero, errors.New("plugin: model stream sender and settlement are required")
	}
	if source == nil {
		return settle(nil, chat.ErrNilStream)
	}
	var rejected error
	response, err := chat.Collect(func(accept func(*chat.ResponseDelta, error) bool) {
		for delta, cause := range source {
			if !accept(delta, cause) {
				return
			}
			if rejected = send(ctx, *delta); rejected != nil {
				return
			}
		}
	})
	if rejected != nil {
		return zero, rejected
	}
	return settle(response, err)
}

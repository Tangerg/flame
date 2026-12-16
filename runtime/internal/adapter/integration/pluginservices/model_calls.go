package pluginservices

import (
	"context"
	"errors"
	"iter"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
	"github.com/samber/lo"
)

// ModelImplementations answer every backend's independent model calls; the
// grant of each call decides whether it may use them.
func (o *CallComposition) ModelImplementations(resolve modeladapter.ChatModelResolver) ([]frame.Implementation, error) {
	if lo.IsNil(resolve) {
		return nil, errors.New("model composition: selected model resolver is required")
	}
	call, err := pluginsdk.SelectedModelImplementation(func(ctx context.Context, _ string, input pluginsdk.ModelCallRequest) (response *chat.Response, returned error) {
		selected, request, release, err := o.captureIndependent(ctx, resolve, input)
		if err != nil {
			return nil, err
		}
		defer func() { returned = errors.Join(returned, release()) }()
		return selected.Model().Call(ctx, request)
	})
	if err != nil {
		return nil, err
	}
	stream, err := pluginsdk.SelectedModelStreamImplementation(func(ctx context.Context, _ string, input pluginsdk.ModelCallRequest) iter.Seq2[*chat.ResponseDelta, error] {
		return func(yield func(*chat.ResponseDelta, error) bool) {
			sender := &modelStreamSender{yield: yield}
			defer sender.finish()
			selected, request, release, err := o.captureIndependent(ctx, resolve, input)
			if err != nil {
				sender.fail(err)
				return
			}
			defer func() {
				if err := release(); err != nil {
					sender.fail(err)
				}
			}()
			streamer, ok := selected.Model().(chat.Streamer)
			if !ok {
				sender.fail(errors.New("model call: selected provider does not support streaming"))
				return
			}
			sender.relay(streamer.Stream(ctx, request))
		}
	})
	if err != nil {
		return nil, err
	}
	return []frame.Implementation{call, stream}, nil
}

func (o *CallComposition) captureIndependent(ctx context.Context, resolve modeladapter.ChatModelResolver, input pluginsdk.ModelCallRequest) (modeladapter.SelectedChat, *chat.Request, func() error, error) {
	if err := input.Validate(); err != nil {
		return modeladapter.SelectedChat{}, nil, nil, err
	}
	invocation, found := framecall.InvocationFrom(ctx)
	if !found {
		return modeladapter.SelectedChat{}, nil, nil, errors.New("model call: independent invocation is required")
	}
	if invocation.ID == executionctx.EndpointOwner(ctx) {
		return modeladapter.SelectedChat{}, nil, nil, errors.New("model call: independent invocation cannot claim its executing owner identity")
	}

	selection, err := flamemodel.NewWithReasoningEffort(input.Selection.Provider, input.Selection.Model, input.Selection.ReasoningEffort)
	if err != nil {
		return modeladapter.SelectedChat{}, nil, nil, err
	}
	selection, err = o.SelectModel(ctx, modelapp.SelectionInput{
		Context: flamemodel.SelectionContext{Use: flamemodel.Independent, Limits: &flamemodel.SelectionLimits{
			InputKind: flamemodel.RequestBytes, MaxInputBytes: input.Budget.MaxRequestBytes, MaxOutputTokens: input.Budget.MaxOutputTokens,
		}},
		Proposed: selection,
		Request:  &input.Request,
	})
	if err != nil {
		return modeladapter.SelectedChat{}, nil, nil, err
	}
	resolved, err := resolve.ResolveChat(ctx, selection)
	if err != nil {
		return modeladapter.SelectedChat{}, nil, nil, err
	}
	selected, err := modeladapter.NewSelectedChat(selection, resolved)
	if err != nil {
		return modeladapter.SelectedChat{}, nil, nil, errors.Join(err, resolved.Close(ctx))
	}
	captured, release, err := o.capture(ctx, selected, flamemodel.Independent, func() error { return resolved.Close(ctx) }, input.Budget.Admit)
	if err != nil {
		return modeladapter.SelectedChat{}, nil, nil, err
	}
	request := input.Request.Clone()
	request.Options.Model = selection.Model()
	request.Options.ReasoningEffort = chat.ReasoningEffort(selection.ReasoningEffort())
	return captured, request, release, nil
}

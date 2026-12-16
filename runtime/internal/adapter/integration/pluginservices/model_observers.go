package pluginservices

import (
	"context"
	"errors"
	"iter"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	framecall "github.com/Tangerg/frame/sdk/go/call"

	frame "github.com/Tangerg/frame/sdk/go"
	framehost "github.com/Tangerg/frame/sdk/go/host"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
)

type CallComposition struct {
	calls     *CommandCalls
	admission framehost.Admission
	mu        sync.Mutex
	captures  map[*modelCapture]struct{}
}

func NewCallComposition(calls *CommandCalls, admission framehost.Admission) (*CallComposition, error) {
	if calls == nil || !admission.Valid() {
		return nil, errors.New("model composition: installed calls and admission are required")
	}
	return &CallComposition{calls: calls, admission: admission, captures: make(map[*modelCapture]struct{})}, nil
}

func (o *CallComposition) Resolve(ctx context.Context) ([]plugins.ContributionBinding, error) {
	contract, err := pluginsdk.ModelObserverContract()
	if err != nil {
		return nil, err
	}
	return plugins.ResolveComposition(ctx, o.calls.installations, o.calls.compositions, contract)
}

func (o *CallComposition) Validate(ctx context.Context, bindings []plugins.ContributionBinding) error {
	for _, binding := range bindings {
		if err := o.admitBinding(ctx, binding); err != nil {
			return err
		}
	}
	return nil
}

func (o *CallComposition) admitBinding(ctx context.Context, binding plugins.ContributionBinding) error {
	contract, err := pluginsdk.ModelObserverContract()
	if err != nil {
		return err
	}
	location, err := o.calls.resolveContribution(ctx, plugins.CallRequest{Installation: binding.InstallationID(), Digest: binding.Digest, Contribution: binding.ContributionID, Contract: contract})
	if err != nil {
		return err
	}
	if !location.SameContribution(binding) {
		return plugin.ErrStale
	}
	return nil
}

func (o *CallComposition) Bind(model chat.Model, streamer chat.Streamer, bindings []plugins.ContributionBinding) (chat.Model, chat.Streamer) {
	for index := len(bindings) - 1; index >= 0; index-- {
		layer := &observedModel{owner: o, binding: bindings[index], next: model, nextStream: streamer}
		model = layer
		if streamer != nil {
			streaming := &streamedObservedModel{observedModel: layer}
			model, streamer = streaming, streaming
		}
	}
	return model, streamer
}

type observedModel struct {
	owner      *CallComposition
	binding    plugins.ContributionBinding
	next       chat.Model
	nextStream chat.Streamer
}

type streamedObservedModel struct{ *observedModel }

func (o *observedModel) prepare(ctx context.Context, request *chat.Request) (*backend.Lease, framecall.Invocation, error) {
	if err := request.Validate(); err != nil {
		return nil, framecall.Invocation{}, err
	}
	invocation, found := framecall.InvocationFrom(ctx)
	if !found {
		return nil, framecall.Invocation{}, errInvocationRequired
	}
	if err := o.owner.admitBinding(ctx, o.binding); err != nil {
		return nil, framecall.Invocation{}, err
	}
	borrowed, err := borrowContribution(ctx, o.owner.calls.backends, o.binding)
	if err != nil {
		return nil, framecall.Invocation{}, err
	}
	return borrowed, invocation, nil
}

func (o *observedModel) Call(ctx context.Context, request *chat.Request) (_ *chat.Response, returned error) {
	method, err := pluginsdk.ModelObserverCallMethod()
	if err != nil {
		return nil, notExecuted(err)
	}
	ctx, err = enterContributionPhase(ctx, o.binding)
	if err != nil {
		return nil, notExecuted(err)
	}
	borrowed, invocation, err := o.prepare(ctx, request)
	if err != nil {
		return nil, notExecuted(err)
	}
	defer func() { returned = errors.Join(returned, borrowed.Close()) }()
	frozen := request.Clone()
	input, err := framevalue.EncodeJSON(frozen)
	if err != nil {
		return nil, notExecuted(err)
	}
	admission := &observedContinuation{request: input, id: invocation.ID}
	next, err := pluginsdk.ModelCallImplementation(func(requestCtx context.Context, id string, request chat.Request) (*chat.Response, error) {
		if err := admission.enter(id, request); err != nil {
			return nil, err
		}
		calling, release := modelContinuationContext(ctx, requestCtx)
		defer release()
		if err := frame.ContextError(calling); err != nil {
			failure := notExecuted(err)
			admission.finish(nil, failure)
			return nil, failure
		}
		response, err := o.next.Call(calling, frozen.Clone())
		admission.finish(response, err)
		return response, err
	})
	if err != nil {
		return nil, notExecuted(err)
	}
	observerErr := borrowed.Call(ctx, o.binding.ContributionID.String(), func(ctx context.Context, service frame.Service) error {
		_, err := method.Command(ctx, service, admission.id, *frozen)
		return err
	}, next)
	return admission.outcome(observerErr)
}

func (o *streamedObservedModel) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	frozen := request.Clone()
	return func(yield func(*chat.ResponseDelta, error) bool) {
		method, err := pluginsdk.ModelObserverStreamMethod()
		if err != nil {
			yield(nil, notExecuted(err))
			return
		}
		calling, err := enterContributionPhase(ctx, o.binding)
		if err != nil {
			yield(nil, notExecuted(err))
			return
		}
		borrowed, invocation, err := o.prepare(calling, frozen)
		if err != nil {
			yield(nil, notExecuted(err))
			return
		}
		consumer, listening := yield, true
		yield = func(delta *chat.ResponseDelta, err error) bool {
			listening = listening && consumer(delta, err)
			return listening
		}
		defer func() {
			if err := borrowed.Close(); err != nil && listening {
				yield(nil, err)
			}
		}()
		input, err := framevalue.EncodeJSON(frozen)
		if err != nil {
			yield(nil, notExecuted(err))
			return
		}
		admission := &observedContinuation{request: input, id: invocation.ID}
		next, err := pluginsdk.ModelStreamImplementation(o.continuation(calling, frozen, admission))
		if err != nil {
			yield(nil, notExecuted(err))
			return
		}
		observed, err := frame.NewCommandInvocation(admission.id, method.Method().Name(), input)
		if err != nil {
			yield(nil, notExecuted(err))
			return
		}
		consumed, observerErr := admission.forward(calling, borrowed, o.binding.ContributionID.String(), observed, next, yield)
		if !consumed {
			return
		}
		if _, err := admission.outcome(observerErr); err != nil {
			yield(nil, err)
		}
	}
}

func (o *streamedObservedModel) continuation(calling context.Context, frozen *chat.Request, admission *observedContinuation) func(context.Context, string, chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return func(requestCtx context.Context, id string, request chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
		return func(yield func(*chat.ResponseDelta, error) bool) {
			if err := admission.enter(id, request); err != nil {
				yield(nil, err)
				return
			}
			continuation, release := modelContinuationContext(calling, requestCtx)
			defer release()
			if err := frame.ContextError(continuation); err != nil {
				failure := notExecuted(err)
				admission.finish(nil, failure)
				yield(nil, failure)
				return
			}
			admission.relay(continuation, o.nextStream.Stream(continuation, frozen.Clone()), yield)
		}
	}
}

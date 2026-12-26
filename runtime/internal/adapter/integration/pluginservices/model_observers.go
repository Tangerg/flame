package pluginservices

import (
	"context"
	"iter"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
)

func (o *CallComposition) Resolve(ctx context.Context) ([]plugin.ContributionSource, error) {
	contract, err := pluginsdk.ModelObserverContract()
	if err != nil {
		return nil, err
	}
	return plugins.ResolveComposition(ctx, o.calls.installations, o.calls.compositions, contract)
}

// Bind lets each observer see every exchange with next, the first one outermost.
func (o *CallComposition) Bind(next chat.Streamer, sources []plugin.ContributionSource) chat.Streamer {
	for _, source := range slices.Backward(sources) {
		next = &observedModel{owner: o, source: source, next: next}
	}
	return next
}

type observedModel struct {
	owner  *CallComposition
	source plugin.ContributionSource
	next   chat.Streamer
}

func (o *observedModel) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	frozen := request.Clone()
	return func(yield func(*chat.ResponseDelta, error) bool) {
		sender := &modelStreamSender{yield: yield}
		defer sender.finish()
		sender.fail(o.observe(ctx, frozen, sender))
	}
}

func (o *observedModel) observe(ctx context.Context, frozen *chat.Request, sender *modelStreamSender) error {
	method, err := pluginsdk.ModelObserverStreamMethod()
	if err != nil {
		return notExecuted(err)
	}
	invocation, found := framecall.InvocationFrom(ctx)
	if !found {
		return notExecuted(errInvocationRequired)
	}
	input, err := framevalue.EncodeJSON(frozen)
	if err != nil {
		return notExecuted(err)
	}
	observed, err := frame.NewCommandInvocation(invocation.ID, method.Method().Name(), input)
	if err != nil {
		return notExecuted(err)
	}
	calling, err := enterContributionPhase(ctx, o.source)
	if err != nil {
		return notExecuted(err)
	}
	admission := &observedContinuation{request: input, id: invocation.ID}
	next, err := pluginsdk.ModelStreamImplementation(o.continuation(calling, frozen, admission))
	if err != nil {
		return notExecuted(err)
	}
	lease, err := borrowContribution(calling, o.owner.calls.backends, o.source)
	if err != nil {
		return notExecuted(err)
	}
	defer lease.Release(ctx)
	return admission.outcome(admission.forward(calling, lease, o.source.Contribution.String(), observed, next, sender))
}

func (o *observedModel) continuation(calling context.Context, frozen *chat.Request, admission *observedContinuation) func(context.Context, string, chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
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
				admission.finish(failure)
				yield(nil, failure)
				return
			}
			admission.relay(continuation, o.next.Stream(continuation, frozen.Clone()), yield)
		}
	}
}

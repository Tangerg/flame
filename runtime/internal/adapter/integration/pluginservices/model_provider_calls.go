package pluginservices

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"time"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/embedding"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/google/uuid"
)

func (p *ModelProviders) OpenEmbedding(ctx context.Context, selection flamemodel.Selection, entry provider.Provider) (_ modeladapter.ResolvedEmbedding, returned error) {
	use, profile, connection, err := p.openUse(ctx, entry)
	if err != nil {
		return modeladapter.ResolvedEmbedding{}, err
	}
	defer func() {
		if returned != nil {
			returned = errors.Join(returned, use.Close(ctx))
		}
	}()
	ctx, leave, err := use.enter(ctx)
	if err != nil {
		return modeladapter.ResolvedEmbedding{}, err
	}
	defer leave()
	if profile.Embedding == nil {
		return modeladapter.ResolvedEmbedding{}, modelapp.ErrEmbeddingUnsupported
	}
	method, err := modelprovider.OpenEmbeddingMethod()
	if err != nil {
		return modeladapter.ResolvedEmbedding{}, err
	}
	opened, err := invokeProvider(ctx, use, method, uuid.NewString(), modelprovider.Open{Connection: connection, Model: selection.Model()})
	if err != nil {
		return modeladapter.ResolvedEmbedding{}, err
	}
	use.handle = opened.Handle
	if err := opened.Validate(); err != nil || opened.Provider != selection.Provider() || opened.Model != selection.Model() {
		return modeladapter.ResolvedEmbedding{}, errors.New("model providers: invalid embedding construction")
	}
	return modeladapter.NewResolvedEmbedding(&providerEmbedding{use: use}, opened.Space, modeladapter.Pricing(profile.ID, profile.Models), use.Close)
}

func (p *ModelProviders) RemoteModels(ctx context.Context, source extension.ContributionSource, entry provider.Provider) (_ []string, returned error) {
	use, profile, connection, err := p.openUse(ctx, entry)
	if err != nil {
		return nil, err
	}
	defer func() { returned = errors.Join(returned, use.Close(ctx)) }()
	if use.binding.ContributionSource() != source {
		return nil, modelapp.ErrProviderChanged
	}
	if profile.ModelSource != modelprovider.EndpointModels {
		return nil, errors.New("model providers: provider uses its published model catalog")
	}
	method, err := modelprovider.RemoteModelsMethod()
	if err != nil {
		return nil, err
	}
	return providerMethod(ctx, use, method, "", connection)
}

func (p *ModelProviders) Verify(ctx context.Context, source extension.ContributionSource, entry provider.Provider) (returned error) {
	use, _, connection, err := p.openUse(ctx, entry)
	if err != nil {
		return err
	}
	defer func() { returned = errors.Join(returned, use.Close(ctx)) }()
	if use.binding.ContributionSource() != source {
		return modelapp.ErrProviderChanged
	}
	method, err := modelprovider.VerifyMethod()
	if err != nil {
		return err
	}
	_, err = providerMethod(ctx, use, method, "", connection)
	return err
}

type providerChat struct{ use *providerUse }

func (p *providerChat) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	if err := request.Validate(); err != nil {
		return nil, notExecuted(err)
	}
	caller, found := framecall.InvocationFrom(ctx)
	if !found {
		return nil, notExecuted(errInvocationRequired)
	}
	method, err := modelprovider.CallMethod()
	if err != nil {
		return nil, notExecuted(err)
	}
	result, err := providerMethod(ctx, p.use, method, caller.ID, modelprovider.ChatRequest{Handle: p.use.handle, Request: *request.Clone()})
	if err != nil {
		return nil, exchangeFailure(err)
	}
	if err := result.Validate(); err != nil {
		return result.Response, unconfirmedProvider(err)
	}
	return result.Response, providerFailure(result.Failure)
}

type streamingProviderChat struct{ *providerChat }

func (p *streamingProviderChat) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	request = request.Clone()
	return func(yield func(*chat.ResponseDelta, error) bool) {
		sender := &modelStreamSender{yield: yield}
		defer sender.finish()
		p.stream(ctx, request, sender)
	}
}

func (p *streamingProviderChat) stream(ctx context.Context, request *chat.Request, sender *modelStreamSender) {
	if err := request.Validate(); err != nil {
		sender.fail(notExecuted(err))
		return
	}
	caller, found := framecall.InvocationFrom(ctx)
	if !found {
		sender.fail(notExecuted(errInvocationRequired))
		return
	}
	method, err := modelprovider.StreamMethod()
	if err != nil {
		sender.fail(notExecuted(err))
		return
	}
	calling, leave, err := p.use.enter(ctx)
	if err != nil {
		sender.fail(notExecuted(err))
		return
	}
	defer leave()
	calling, err = providerContext(calling, p.use.binding, caller.ID)
	if err != nil {
		sender.fail(notExecuted(err))
		return
	}
	borrowed, err := borrowContribution(calling, p.use.owner.config.Backends, p.use.binding)
	if err != nil {
		sender.fail(notExecuted(err))
		return
	}
	defer func() {
		if err := borrowed.Close(); err != nil {
			sender.fail(err)
		}
	}()
	relay := providerRelay{sender: sender}
	var receipt modelprovider.StreamReceipt
	err = borrowed.Call(calling, p.use.binding.ContributionID.String(), func(ctx context.Context, service frame.Service) error {
		var err error
		receipt, err = method.Command(ctx, service, caller.ID, modelprovider.ChatRequest{Handle: p.use.handle, Request: *request}, relay.chunk)
		return err
	})
	switch {
	case sender.stopped:
		return
	case err != nil:
		sender.fail(exchangeFailure(err))
	default:
		relay.settle(receipt)
	}
}

// providerRelay holds back the terminal delta until the receipt confirms the
// complete response it ends.
type providerRelay struct {
	sender   *modelStreamSender
	received chat.ResponseAccumulator
	terminal *chat.ResponseDelta
}

func (r *providerRelay) chunk(_ context.Context, delta chat.ResponseDelta) error {
	if err := r.received.Add(&delta); err != nil {
		return err
	}
	if delta.FinishReason != "" {
		r.terminal = &delta
		return nil
	}
	if !r.sender.send(&delta) {
		return errStreamAbandoned
	}
	return nil
}

func (r *providerRelay) settle(receipt modelprovider.StreamReceipt) {
	var response *chat.Response
	if r.terminal != nil {
		var err error
		response, err = r.received.Response()
		if err != nil {
			r.sender.fail(unconfirmedProvider(err))
			return
		}
	}
	if err := receipt.VerifyResponse(response); err != nil {
		r.sender.fail(unconfirmedProvider(err))
		return
	}
	if r.terminal != nil && !r.sender.send(r.terminal) {
		return
	}
	r.sender.fail(providerFailure(receipt.Failure))
}

type providerCounter struct{ use *providerUse }

func (p *providerCounter) CountInputTokens(ctx context.Context, request *chat.Request) (int64, error) {
	if err := request.Validate(); err != nil {
		return 0, notExecuted(err)
	}
	method, err := modelprovider.CountMethod()
	if err != nil {
		return 0, notExecuted(err)
	}
	result, err := providerMethod(ctx, p.use, method, uuid.NewString(), modelprovider.ChatRequest{Handle: p.use.handle, Request: *request.Clone()})
	if err != nil {
		return 0, exchangeFailure(err)
	}
	if err := result.Validate(); err != nil {
		return 0, unconfirmedProvider(err)
	}
	if err := providerFailure(result.Failure); err != nil {
		return 0, err
	}
	return *result.Count, nil
}

type providerEmbedding struct{ use *providerUse }

func (p *providerEmbedding) Call(ctx context.Context, request *embedding.Request) (*embedding.Response, error) {
	if err := request.Validate(); err != nil {
		return nil, notExecuted(err)
	}
	caller, found := framecall.InvocationFrom(ctx)
	if !found {
		return nil, notExecuted(errInvocationRequired)
	}
	method, err := modelprovider.EmbedMethod()
	if err != nil {
		return nil, err
	}
	input := modelprovider.EmbeddingRequest{Handle: p.use.handle, Request: *request.Clone()}
	result, err := providerMethod(ctx, p.use, method, caller.ID, input)
	if err != nil {
		return nil, exchangeFailure(err)
	}
	if err := result.Validate(); err != nil {
		return nil, unconfirmedProvider(err)
	}
	return result.Response, providerFailure(result.Failure)
}

func providerFailure(failure *modelprovider.Failure) error {
	if failure == nil {
		return nil
	}
	if err := failure.Validate(); err != nil {
		return unconfirmedProvider(err)
	}
	kind := run.FailureInternal
	cause := errors.New("model provider: " + string(failure.Kind))
	switch failure.Kind {
	case modelprovider.Canceled:
		cause = context.Canceled
	case modelprovider.Timeout:
		kind, cause = run.FailureTimeout, context.DeadlineExceeded
	case modelprovider.InvalidCredentials:
		kind = run.FailureInvalidCredentials
	case modelprovider.InsufficientBalance:
		kind = run.FailureInsufficientBalance
	case modelprovider.RateLimited:
		kind = run.FailureRateLimited
	case modelprovider.ProviderRejected:
		kind = run.FailureProviderRejected
	case modelprovider.ProviderUnavailable:
		kind = run.FailureProviderUnavailable
		if failure.Execution == coreinvocation.FailureUnknown {
			kind = run.FailureReplyInterrupted
		}
	case modelprovider.Internal:
	}
	var delay time.Duration
	if kind.AllowsRetryAfter() {
		delay = time.Duration(min(failure.RetryAfterMillis, run.MaximumRetryAfter.Milliseconds())) * time.Millisecond
	}
	return &coreinvocation.Failure{Kind: failure.Execution, Cause: &run.FailureError{Kind: kind, RetryAfter: delay, Err: cause}}
}

// Frame marks every failure that may follow dispatch as an unknown outcome;
// any other failure, a provider refusal included, never ran the exchange.
func exchangeFailure(err error) error {
	if errors.Is(err, frame.ErrOutcomeUnknown) {
		return unconfirmedProvider(err)
	}
	return notExecuted(err)
}

func unconfirmedProvider(err error) error {
	return &coreinvocation.Failure{Kind: coreinvocation.FailureUnknown, Cause: &run.FailureError{Kind: run.FailureReplyInterrupted, Err: fmt.Errorf("model provider: exchange is unconfirmed: %w", err)}}
}

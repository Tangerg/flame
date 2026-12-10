package pluginservices

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"time"

	framemcp "github.com/Tangerg/frame/sdk/go/mcp"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"

	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/embedding"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/google/uuid"
)

func (p *ModelProviders) OpenEmbedding(ctx context.Context, selection flamemodel.Selection, connection modelprovider.Connection) (_ modeladapter.ResolvedEmbedding, returned error) {
	use, profile, err := p.openUse(ctx, connection)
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

func (p *ModelProviders) RemoteModels(ctx context.Context, connection modelprovider.Connection) (_ []string, returned error) {
	use, profile, err := p.openUse(ctx, connection)
	if err != nil {
		return nil, err
	}
	defer func() { returned = errors.Join(returned, use.Close(ctx)) }()
	if profile.ModelSource != modelprovider.EndpointModels {
		return nil, errors.New("model providers: provider uses its published model catalog")
	}
	method, err := modelprovider.RemoteModelsMethod()
	if err != nil {
		return nil, err
	}
	return providerMethod(ctx, use, method, "", connection)
}

func (p *ModelProviders) Verify(ctx context.Context, connection modelprovider.Connection) (returned error) {
	use, _, err := p.openUse(ctx, connection)
	if err != nil {
		return err
	}
	defer func() { returned = errors.Join(returned, use.Close(ctx)) }()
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
	caller, err := pluginmcp.InvocationFromContext(ctx)
	if err != nil {
		return nil, notExecuted(err)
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
		sender := newModelStreamSender(yield)
		defer sender.finish()
		stream, release, err := p.openStream(ctx, request)
		if err != nil {
			sender.fail(notExecuted(err))
			return
		}
		defer func() {
			if err := release(); err != nil {
				sender.fail(err)
			}
		}()
		relayProviderStream(sender, stream)
	}
}

type providerStream = iter.Seq2[pluginmcp.StreamValue[chat.ResponseDelta, modelprovider.StreamReceipt], error]

func (p *streamingProviderChat) openStream(ctx context.Context, request *chat.Request) (_ providerStream, _ func() error, err error) {
	if err := request.Validate(); err != nil {
		return nil, nil, err
	}
	caller, err := pluginmcp.InvocationFromContext(ctx)
	if err != nil {
		return nil, nil, err
	}
	calling, leave, err := p.use.enter(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if err != nil {
			leave()
		}
	}()
	calling, err = providerContext(calling, p.use.binding, caller.ID)
	if err != nil {
		return nil, nil, err
	}
	borrowed, err := borrowContribution(calling, p.use.owner.config.Connections, p.use.binding)
	if err != nil {
		return nil, nil, err
	}
	release := func() error {
		defer leave()
		return borrowed.Close()
	}
	method, err := modelprovider.StreamMethod()
	if err != nil {
		return nil, nil, errors.Join(err, borrowed.Close())
	}
	exported, err := pluginmcp.NewCapabilityBinding(borrowed.Session(), p.use.binding.Export, p.use.owner.contract)
	if err != nil {
		return nil, nil, errors.Join(err, borrowed.Close())
	}
	binding, err := exported.Method(method.Name())
	if err != nil {
		return nil, nil, errors.Join(err, borrowed.Close())
	}
	input := modelprovider.ChatRequest{Handle: p.use.handle, Request: *request}
	limits := pluginmcp.CallbackLimits{MaxRequestBytes: sdk.DefaultMaxLineLength, MaxResponseBytes: sdk.DefaultMaxLineLength}
	return method.StreamWithMetadata(borrowed.Context(), binding, p.use.owner.config.Callbacks, limits, pluginmcp.CommandID(caller.ID), input, sdk.ParamsBase{}), release, nil
}

func relayProviderStream(sender *modelStreamSender, stream providerStream) {
	var received chat.ResponseAccumulator
	var terminal *chat.ResponseDelta
	for value, err := range stream {
		if err != nil {
			sender.fail(unconfirmedProvider(err))
			return
		}
		if chunk, ok := value.Chunk(); ok {
			delta := (*chat.ResponseDelta)(&chunk)
			if err := received.Add(delta); err != nil {
				sender.fail(unconfirmedProvider(err))
				return
			}
			if delta.FinishReason != "" {
				terminal = delta
				continue
			}
			if !sender.send(delta.Clone(), nil) {
				return
			}
			continue
		}
		var response *chat.Response
		if terminal != nil {
			response, err = received.Response()
			if err != nil {
				sender.fail(unconfirmedProvider(err))
				return
			}
		}
		receipt, ok := value.Result()
		if !ok {
			sender.fail(unconfirmedProvider(pluginmcp.ErrStreamUnconfirmed))
			return
		}
		if err := receipt.VerifyResponse(response); err != nil {
			sender.fail(unconfirmedProvider(err))
			return
		}
		if terminal != nil && !sender.send(terminal, nil) {
			return
		}
		sender.fail(providerFailure(receipt.Failure))
		return
	}
	sender.fail(unconfirmedProvider(pluginmcp.ErrStreamUnconfirmed))
}

type providerCounter struct{ use *providerUse }

func (p *providerCounter) CountInputTokens(ctx context.Context, request *chat.Request) (int64, error) {
	if err := request.Validate(); err != nil {
		return 0, err
	}
	method, err := modelprovider.CountMethod()
	if err != nil {
		return 0, err
	}
	result, err := providerMethod(ctx, p.use, method, uuid.NewString(), modelprovider.ChatRequest{Handle: p.use.handle, Request: *request.Clone()})
	if err != nil {
		return 0, err
	}
	if err := errors.Join(result.Validate(), providerFailure(result.Failure)); err != nil {
		return 0, err
	}
	return *result.Count, nil
}

type providerEmbedding struct{ use *providerUse }

func (p *providerEmbedding) Call(ctx context.Context, request *embedding.Request) (*embedding.Response, error) {
	if err := request.Validate(); err != nil {
		return nil, notExecuted(err)
	}
	caller, err := pluginmcp.InvocationFromContext(ctx)
	if err != nil {
		return nil, notExecuted(err)
	}
	method, err := modelprovider.EmbedMethod()
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return nil, notExecuted(err)
	}
	input := modelprovider.EmbeddingRequest{Handle: p.use.handle, Request: encoded}
	result, err := providerMethod(ctx, p.use, method, caller.ID, input)
	if err != nil {
		return nil, exchangeFailure(err)
	}
	if err := result.Validate(); err != nil {
		return nil, unconfirmedProvider(err)
	}
	response, err := result.Native()
	return response, errors.Join(err, providerFailure(result.Failure))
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
	case modelprovider.RateLimited:
		kind = run.FailureRateLimited
	case modelprovider.ProviderRejected:
		kind = run.FailureProviderRejected
	case modelprovider.ProviderUnavailable:
		kind = run.FailureProviderUnavailable
	case modelprovider.Internal:
	}
	var delay time.Duration
	if kind.AllowsRetryAfter() {
		delay = time.Duration(min(failure.RetryAfterMillis, run.MaximumRetryAfter.Milliseconds())) * time.Millisecond
	}
	return &coreinvocation.Failure{Kind: failure.Execution, Cause: &run.FailureError{Kind: kind, RetryAfter: delay, Err: cause}}
}

// A request the transport refused to send never reached the provider; any
// other exchange failure leaves the provider's outcome unknown.
func exchangeFailure(err error) error {
	if errors.Is(err, framemcp.ErrNotSent) {
		return notExecuted(err)
	}
	return unconfirmedProvider(err)
}

func unconfirmedProvider(err error) error {
	return &coreinvocation.Failure{Kind: coreinvocation.FailureUnknown, Cause: &run.FailureError{Kind: run.FailureProviderUnavailable, Err: fmt.Errorf("model provider: exchange is unconfirmed: %w", err)}}
}

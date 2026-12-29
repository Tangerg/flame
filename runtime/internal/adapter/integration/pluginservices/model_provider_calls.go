package pluginservices

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"time"

	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/embedding"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	otelchat "github.com/Tangerg/scope/otel/chat"
)

func (p *ModelProviders) ResolveChat(ctx context.Context, selection flamemodel.Selection) (modeladapter.Chat, error) {
	exchange, err := p.exchangeWith(ctx, selection)
	if err != nil {
		return modeladapter.Chat{}, modeladapter.SelectionFailure(selection, err)
	}
	streamer, err := exchange.streamer()
	if err != nil {
		return modeladapter.Chat{}, err
	}
	config := modeladapter.ChatConfig{Selection: selection, Provider: exchange.provider, Streamer: streamer}
	if exchange.provider.TokenCounting {
		config.Counter = exchange.countInputTokens
	}
	return modeladapter.NewChat(config)
}

func (p *ModelProviders) ResolveEmbedding(ctx context.Context, selection flamemodel.Selection) (modeladapter.Embedding, error) {
	exchange, err := p.exchangeWith(ctx, selection)
	if err != nil {
		return modeladapter.Embedding{}, &models.SelectionError{Selection: selection, Cause: err}
	}
	if exchange.provider.Embedding == nil {
		return modeladapter.Embedding{}, &models.SelectionError{Selection: selection, Cause: models.ErrEmbeddingUnsupported}
	}
	return modeladapter.Embedding{Profile: exchange.provider.Profile, Exchange: exchange.embed}, nil
}

func (p *ModelProviders) Pending(ctx context.Context, selection flamemodel.Selection) error {
	source, err := p.current(ctx, selection.Provider())
	if err != nil {
		return err
	}
	return p.config.Backends.Pending([]plugin.Dependency{source.Dependency()})
}

func (p *ModelProviders) exchangeWith(ctx context.Context, selection flamemodel.Selection) (modelExchange, error) {
	if err := selection.ValidateExact(); err != nil {
		return modelExchange{}, err
	}
	source, err := p.current(ctx, selection.Provider())
	if err != nil {
		return modelExchange{}, err
	}
	profiles, err := p.profiles(ctx, source, []string{selection.Provider()})
	if err != nil {
		return modelExchange{}, err
	}
	return modelExchange{providers: p, selection: selection, provider: profiles[selection.Provider()]}, nil
}

// modelExchange sends the requests to a selected model.
type modelExchange struct {
	providers *ModelProviders
	selection flamemodel.Selection
	provider  models.ProviderProfile
}

type providerCall struct {
	lease        *backendadapter.Lease
	contribution plugin.ContributionID
	connection   modelprovider.Connection
}

// perform runs one exchange. Nothing has reached the provider before call runs.
func (e modelExchange) perform(ctx context.Context, call func(context.Context, providerCall) error) error {
	source, err := e.providers.current(ctx, e.selection.Provider())
	if err != nil {
		return e.unreached(err)
	}
	source, lease, err := e.providers.config.Backends.BorrowContribution(ctx, source)
	if err != nil {
		return e.unreached(err)
	}
	defer lease.Release(ctx)
	if implementationOf(source, lease) != e.provider.Implementation {
		return e.unreached(models.ErrProviderChanged)
	}
	entry, err := e.providers.config.Connections.Get(ctx, e.selection.Provider())
	if err != nil {
		return e.unreached(err)
	}
	connection, err := e.provider.Reach(entry)
	if err != nil {
		return e.unreached(err)
	}
	calling, err := providerContext(ctx, source)
	if err != nil {
		return e.unreached(err)
	}
	return exchangeFailure(call(calling, providerCall{lease: lease, contribution: source.Contribution, connection: connection}))
}

func (e modelExchange) unreached(cause error) error {
	return notExecuted(modeladapter.SelectionFailure(e.selection, cause))
}

func (e modelExchange) named(request *chat.Request) *chat.Request {
	named := request.Clone()
	named.Options.Model = e.selection.Model()
	return named
}

// streamer names the model before the telemetry reads the request.
func (e modelExchange) streamer() (chat.Streamer, error) {
	telemetry, err := otelchat.NewMiddleware(otelchat.MiddlewareConfig{Provider: e.selection.Provider()})
	if err != nil {
		return nil, err
	}
	observed := telemetry.Stream(chat.StreamerFunc(e.stream))
	return chat.StreamerFunc(func(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
		return observed.Stream(ctx, e.named(request))
	}), nil
}

func (e modelExchange) stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return func(yield func(*chat.ResponseDelta, error) bool) {
		sender := &modelStreamSender{yield: yield}
		defer sender.finish()
		method, err := modelprovider.StreamMethod()
		if err != nil {
			sender.fail(notExecuted(err))
			return
		}
		relay := providerRelay{sender: sender}
		var receipt modelprovider.StreamReceipt
		err = e.perform(ctx, func(ctx context.Context, call providerCall) error {
			return call.lease.Call(ctx, call.contribution.String(), func(ctx context.Context, service frame.Service) error {
				invocation, _ := framecall.InvocationFrom(ctx)
				var err error
				receipt, err = method.Command(ctx, service, invocation.ID, modelprovider.ChatRequest{Connection: call.connection, Request: *request}, relay.chunk)
				return err
			})
		})
		if err != nil {
			sender.fail(err)
			return
		}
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

func (e modelExchange) countInputTokens(ctx context.Context, request *chat.Request) (int64, error) {
	method, err := modelprovider.CountMethod()
	if err != nil {
		return 0, notExecuted(err)
	}
	var counted modelprovider.TokenCount
	err = e.perform(ctx, func(ctx context.Context, call providerCall) error {
		var err error
		counted, err = backendadapter.Invoke(ctx, call.lease, call.contribution, method, modelprovider.ChatRequest{Connection: call.connection, Request: *e.named(request)})
		return err
	})
	if err != nil {
		return 0, err
	}
	if err := counted.Validate(); err != nil {
		return 0, notExecuted(err)
	}
	if err := providerFailure(counted.Failure); err != nil {
		return 0, err
	}
	return *counted.Count, nil
}

func (e modelExchange) embed(ctx context.Context, request *embedding.Request) (*embedding.Response, string, error) {
	method, err := modelprovider.EmbedMethod()
	if err != nil {
		return nil, "", notExecuted(err)
	}
	var answered modelprovider.EmbeddingResult
	err = e.perform(ctx, func(ctx context.Context, call providerCall) error {
		var err error
		answered, err = backendadapter.Invoke(ctx, call.lease, call.contribution, method, modelprovider.EmbeddingRequest{Connection: call.connection, Request: *request})
		return err
	})
	if err != nil {
		return nil, "", err
	}
	if err := answered.Validate(); err != nil {
		return nil, "", unconfirmedProvider(err)
	}
	return answered.Response, answered.Space, providerFailure(answered.Failure)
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
	switch {
	case err == nil:
		return nil
	case errors.Is(err, frame.ErrOutcomeUnknown):
		return unconfirmedProvider(err)
	default:
		return notExecuted(err)
	}
}

func unconfirmedProvider(err error) error {
	return &coreinvocation.Failure{Kind: coreinvocation.FailureUnknown, Cause: &run.FailureError{Kind: run.FailureReplyInterrupted, Err: fmt.Errorf("model provider: exchange is unconfirmed: %w", err)}}
}

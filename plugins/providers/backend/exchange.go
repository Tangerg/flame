package main

import (
	"context"
	"errors"
	"io"
	"iter"
	"math"
	"net"
	"net/http"
	"strconv"
	"time"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/Tangerg/scope/httpguard"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
)

// gateway answers each request with a client built from the connection that the
// request brings, and keeps nothing of it. Runtime names an exchange once, never
// sends it again and keeps the conversation itself.
type gateway struct {
	http        *http.Client
	deployments azureDeployments
}

func (g gateway) admit(request interface{ Validate() error }, connection modelprovider.Connection) (providerProfile, target, error) {
	if request.Validate() != nil {
		return providerProfile{}, target{}, invalidInput("model provider: invalid request")
	}
	profile, known := providers.lookup(connection.Provider)
	if !known || profile.metadata.Admit(connection) != nil {
		return providerProfile{}, target{}, invalidInput("model provider: invalid connection")
	}
	return profile, target{Connection: connection, http: g.http}, nil
}

func invalidInput(message string) error {
	return &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: message}
}

func exchange(ctx context.Context, client chat.Streamer, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return client.Stream(httpguard.WithEventStream(ctx), request)
}

func (g gateway) stream(ctx context.Context, _ string, request modelprovider.ChatRequest, send frame.Send[chat.ResponseDelta]) (modelprovider.StreamReceipt, error) {
	profile, to, err := g.admit(request, request.Connection)
	if err != nil {
		return modelprovider.StreamReceipt{}, err
	}
	client, err := profile.chat(ctx, to)
	if err != nil {
		return modelprovider.NewStreamReceipt(nil, failure(err))
	}
	return pluginsdk.ForwardModelStream(ctx, exchange(ctx, client, &request.Request), send, func(response *chat.Response, cause error) (modelprovider.StreamReceipt, error) {
		return modelprovider.NewStreamReceipt(response, failure(cause))
	})
}

func (g gateway) count(ctx context.Context, request modelprovider.ChatRequest) (modelprovider.TokenCount, error) {
	profile, to, err := g.admit(request, request.Connection)
	if err != nil {
		return modelprovider.TokenCount{}, err
	}
	client, err := profile.chat(ctx, to)
	if err != nil {
		return modelprovider.TokenCount{Failure: failure(err)}, nil
	}
	counter, offered := client.(inputTokenCounter)
	if !offered {
		return modelprovider.TokenCount{}, invalidInput("model provider: token counting is not offered")
	}
	count, err := counter.CountInputTokens(ctx, &request.Request)
	if err == nil && count < 0 {
		err = errors.New("model provider: negative input count")
	}
	if err != nil {
		return modelprovider.TokenCount{Failure: failure(err)}, nil
	}
	return modelprovider.TokenCount{Count: &count}, nil
}

func (g gateway) embed(ctx context.Context, _ string, request modelprovider.EmbeddingRequest) (modelprovider.EmbeddingResult, error) {
	profile, to, err := g.admit(request, request.Connection)
	if err != nil {
		return modelprovider.EmbeddingResult{}, err
	}
	if profile.embedding == nil {
		return modelprovider.EmbeddingResult{}, invalidInput("model provider: embeddings are not offered")
	}
	client, err := profile.embedding(ctx, to)
	if err != nil {
		return modelprovider.EmbeddingResult{Failure: failure(err)}, nil
	}
	response, err := client.Call(ctx, &request.Request)
	if err == nil && response == nil {
		err = errors.New("model provider: missing embedding response")
	}
	if err != nil {
		return modelprovider.EmbeddingResult{Failure: failure(err)}, nil
	}
	return modelprovider.EmbeddingResult{Response: response, Space: embeddingSpaceID(to.Provider, request.Request.Options.Model, to.BaseURL)}, nil
}

func failure(err error) *modelprovider.Failure {
	if err == nil {
		return nil
	}
	result := &modelprovider.Failure{Kind: modelprovider.Internal, Execution: coreinvocation.ClassifyFailure(err)}
	type httpError interface {
		error
		HTTPStatus() int
		HTTPHeader() http.Header
	}
	matched, answered := errors.AsType[httpError](err)
	network, unreachable := errors.AsType[net.Error](err)
	switch {
	case errors.Is(err, context.Canceled):
		result.Kind = modelprovider.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		result.Kind = modelprovider.Timeout
	case errors.Is(err, errModelExchangeRedirect):
		result.Kind = modelprovider.ProviderRejected
	case answered:
		result.Kind = httpFailure(matched.HTTPStatus())
		if result.Kind == modelprovider.RateLimited || result.Kind == modelprovider.ProviderUnavailable {
			result.RetryAfterMillis = retryAfterMillis(matched.HTTPHeader(), time.Now())
		}
	case unreachable && network.Timeout():
		result.Kind = modelprovider.Timeout
	case unreachable, errors.Is(err, io.ErrUnexpectedEOF):
		result.Kind = modelprovider.ProviderUnavailable
	case result.Execution == coreinvocation.FailureNotExecuted:
		// Scope's model dialect refused to construct the request before dispatch.
		result.Kind = modelprovider.ProviderRejected
	}
	return result
}

// A provider can also state its failure in the body of a successful response.
func httpFailure(status int) modelprovider.FailureKind {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return modelprovider.InvalidCredentials
	case status == http.StatusPaymentRequired:
		return modelprovider.InsufficientBalance
	case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
		return modelprovider.Timeout
	case status == http.StatusTooManyRequests:
		return modelprovider.RateLimited
	case status >= http.StatusBadRequest && status < http.StatusInternalServerError:
		return modelprovider.ProviderRejected
	default:
		return modelprovider.ProviderUnavailable
	}
}

func retryAfterMillis(header http.Header, now time.Time) int64 {
	for _, field := range []struct {
		name          string
		millisPerUnit float64
		acceptsDate   bool
	}{{"Retry-After-Ms", 1, false}, {"Retry-After", float64(time.Second / time.Millisecond), true}} {
		text := header.Get(field.name)
		if quantity, err := strconv.ParseFloat(text, 64); err == nil && quantity >= 0 && quantity*field.millisPerUnit < math.MaxInt64 {
			return int64(quantity * field.millisPerUnit)
		}
		if field.acceptsDate {
			if when, err := http.ParseTime(text); err == nil {
				return max(0, when.Sub(now).Milliseconds())
			}
		}
	}
	return 0
}

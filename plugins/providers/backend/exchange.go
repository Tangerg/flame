package main

import (
	"context"
	"errors"
	"io"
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

// exchange retains nothing. Runtime names a model exchange once, never sends it
// again and keeps the conversation itself.
func exchange[P interface{ Validate() error }, R any](run func(context.Context, P) (R, error)) func(context.Context, string, P) (R, error) {
	return func(ctx context.Context, _ string, request P) (R, error) {
		if err := validRequest(request); err != nil {
			var zero R
			return zero, err
		}
		return run(ctx, request)
	}
}

func validRequest(request interface{ Validate() error }) error {
	if err := request.Validate(); err != nil {
		return &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: "model provider: invalid request"}
	}
	return nil
}

func (s *store) call(ctx context.Context, request modelprovider.ChatRequest) (modelprovider.ChatResult, error) {
	entry, leave, err := s.acquire(ctx, request.Handle, chatClient)
	if err != nil {
		return modelprovider.ChatResult{Failure: notExecuted(err)}, nil
	}
	defer leave()
	if request.Request.Options.Model != "" && request.Request.Options.Model != entry.modelID {
		return modelprovider.ChatResult{Failure: notExecuted(errors.New("model provider: captured model cannot change"))}, nil
	}
	response, err := entry.chat.Call(ctx, request.Request.Clone())
	if err == nil && response == nil {
		err = errors.New("model provider: missing response")
	}
	return modelprovider.ChatResult{Response: response, Failure: failure(err)}, nil
}

func (s *store) count(ctx context.Context, request modelprovider.ChatRequest) (modelprovider.TokenCount, error) {
	entry, leave, err := s.acquire(ctx, request.Handle, chatClient)
	if err != nil {
		return modelprovider.TokenCount{Failure: notExecuted(err)}, nil
	}
	defer leave()
	if entry.count == nil || (request.Request.Options.Model != "" && request.Request.Options.Model != entry.modelID) {
		return modelprovider.TokenCount{Failure: notExecuted(errors.New("model provider: captured counter is unavailable"))}, nil
	}
	count, err := entry.count.CountInputTokens(ctx, request.Request.Clone())
	if err == nil && count < 0 {
		err = errors.New("model provider: negative input count")
	}
	if err != nil {
		return modelprovider.TokenCount{Failure: failure(err)}, nil
	}
	return modelprovider.TokenCount{Count: &count}, nil
}

func (s *store) embed(ctx context.Context, request modelprovider.EmbeddingRequest) (modelprovider.EmbeddingResult, error) {
	entry, leave, err := s.acquire(ctx, request.Handle, embeddingClient)
	if err != nil {
		return modelprovider.EmbeddingResult{Failure: notExecuted(err)}, nil
	}
	defer leave()
	if request.Request.Options.Model != entry.modelID {
		return modelprovider.EmbeddingResult{Failure: notExecuted(errors.New("model provider: captured model cannot change"))}, nil
	}
	response, err := entry.embed.Call(ctx, request.Request.Clone())
	if err == nil && response == nil {
		err = errors.New("model provider: missing embedding response")
	}
	return modelprovider.EmbeddingResult{Response: response, Failure: failure(err)}, nil
}

func (s *store) stream(ctx context.Context, _ string, request modelprovider.ChatRequest, send frame.Send[chat.ResponseDelta]) (modelprovider.StreamReceipt, error) {
	if err := validRequest(request); err != nil {
		return modelprovider.StreamReceipt{}, err
	}
	entry, leave, err := s.acquire(ctx, request.Handle, chatClient)
	if err != nil {
		return modelprovider.StreamReceipt{Failure: notExecuted(err)}, nil
	}
	defer leave()
	if entry.stream == nil || (request.Request.Options.Model != "" && request.Request.Options.Model != entry.modelID) {
		return modelprovider.StreamReceipt{Failure: notExecuted(errors.New("model provider: captured stream is unavailable"))}, nil
	}
	sequence := entry.stream.Stream(httpguard.WithEventStream(ctx), request.Request.Clone())
	return pluginsdk.ForwardModelStream(ctx, sequence, send, func(response *chat.Response, cause error) (modelprovider.StreamReceipt, error) {
		return modelprovider.NewStreamReceipt(response, failure(cause))
	})
}

func notExecuted(err error) *modelprovider.Failure {
	result := failure(err)
	result.Execution = coreinvocation.FailureNotExecuted
	return result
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

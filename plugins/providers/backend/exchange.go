package main

import (
	"context"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"sync/atomic"
	"time"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/Tangerg/scope/httpguard"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
)

func execute[P, R any](ctx context.Context, s *store, invocation frame.Invocation, request P, validate func(P) error, call func(context.Context, P) (R, func(), error)) (R, error) {
	var zero R
	input := invocation.Input()
	prepared, err := pluginstorage.AdmitCommand[R](ctx, s.db, invocation.Member(), invocation.CommandID(), input, func(context.Context) error {
		if err := validate(request); err != nil {
			return &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: "model provider: invalid request"}
		}
		return nil
	})
	if err != nil {
		return zero, err
	}
	if !prepared.NewlyAdmitted() {
		return prepared.Replay()
	}
	result, release, err := call(ctx, request)
	if release != nil {
		defer release()
	}
	if err != nil {
		return zero, err
	}
	encoded, err := pluginsdk.EncodeReply(result, nil, nil)
	if err != nil {
		return zero, err
	}
	if err := prepared.SettleExternal(ctx, encoded, nil); err != nil {
		return zero, err
	}
	return result, nil
}

func (s *store) call(ctx context.Context, request modelprovider.ChatRequest) (modelprovider.ChatResult, func(), error) {
	entry, leave, err := s.acquire(ctx, request.Handle, chatClient)
	if err != nil {
		return modelprovider.ChatResult{Failure: notExecuted(err)}, nil, nil
	}
	if request.Request.Options.Model != "" && request.Request.Options.Model != entry.modelID {
		return modelprovider.ChatResult{Failure: notExecuted(errors.New("model provider: captured model cannot change"))}, leave, nil
	}
	ctx, dispatch := traceDispatch(ctx)
	response, err := entry.chat.Call(ctx, request.Request.Clone())
	if err == nil && response == nil {
		err = errors.New("model provider: missing response")
	}
	return modelprovider.ChatResult{Response: response, Failure: dispatch.failure(err)}, leave, nil
}

func (s *store) count(ctx context.Context, request modelprovider.ChatRequest) (modelprovider.TokenCount, func(), error) {
	entry, leave, err := s.acquire(ctx, request.Handle, chatClient)
	if err != nil {
		return modelprovider.TokenCount{Failure: notExecuted(err)}, nil, nil
	}
	if entry.count == nil || (request.Request.Options.Model != "" && request.Request.Options.Model != entry.modelID) {
		return modelprovider.TokenCount{Failure: notExecuted(errors.New("model provider: captured counter is unavailable"))}, leave, nil
	}
	ctx, dispatch := traceDispatch(ctx)
	count, err := entry.count.CountInputTokens(ctx, request.Request.Clone())
	if err == nil && count < 0 {
		err = errors.New("model provider: negative input count")
	}
	if err != nil {
		return modelprovider.TokenCount{Failure: dispatch.failure(err)}, leave, nil
	}
	return modelprovider.TokenCount{Count: &count}, leave, nil
}

func (s *store) embed(ctx context.Context, request modelprovider.EmbeddingRequest) (modelprovider.EmbeddingResult, func(), error) {
	entry, leave, err := s.acquire(ctx, request.Handle, embeddingClient)
	if err != nil {
		return modelprovider.EmbeddingResult{Failure: notExecuted(err)}, nil, nil
	}
	if request.Request.Options.Model != entry.modelID {
		return modelprovider.EmbeddingResult{Failure: notExecuted(errors.New("model provider: captured model cannot change"))}, leave, nil
	}
	ctx, dispatch := traceDispatch(ctx)
	response, err := entry.embed.Call(ctx, request.Request.Clone())
	if err == nil && response == nil {
		err = errors.New("model provider: missing embedding response")
	}
	return modelprovider.EmbeddingResult{Response: response, Failure: dispatch.failure(err)}, leave, nil
}

func (s *store) stream(ctx context.Context, invocation frame.Invocation, request modelprovider.ChatRequest, send frame.Send[chat.ResponseDelta]) (modelprovider.StreamReceipt, error) {
	return execute(ctx, s, invocation, request, modelprovider.ChatRequest.Validate, func(ctx context.Context, request modelprovider.ChatRequest) (modelprovider.StreamReceipt, func(), error) {
		entry, leave, err := s.acquire(ctx, request.Handle, chatClient)
		if err != nil {
			return modelprovider.StreamReceipt{Failure: notExecuted(err)}, nil, nil
		}
		if entry.stream == nil || (request.Request.Options.Model != "" && request.Request.Options.Model != entry.modelID) {
			return modelprovider.StreamReceipt{Failure: notExecuted(errors.New("model provider: captured stream is unavailable"))}, leave, nil
		}
		ctx, dispatch := traceDispatch(ctx)
		sequence := entry.stream.Stream(httpguard.WithEventStream(ctx), request.Request.Clone())
		receipt, err := pluginsdk.ForwardModelStream(ctx, sequence, send, func(response *chat.Response, cause error) (modelprovider.StreamReceipt, error) {
			return modelprovider.NewStreamReceipt(response, dispatch.failure(cause))
		})
		return receipt, leave, err
	})
}

type dispatchTrace struct {
	acquisitions atomic.Uint64
	connected    atomic.Bool
}

func traceDispatch(ctx context.Context) (context.Context, *dispatchTrace) {
	trace := &dispatchTrace{}
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn: func(string) { trace.acquisitions.Add(1) },
		GotConn: func(httptrace.GotConnInfo) { trace.connected.Store(true) },
	}), trace
}

// A transport error alone says nothing about earlier writes. Only a failed
// dial on the sole connection acquisition proves this exchange never left
// the client. Pool reuse, redirected calls and lost replies stay uncertain.
func (d *dispatchTrace) failure(err error) *modelprovider.Failure {
	result := failure(err)
	if result != nil && result.Execution == coreinvocation.FailureUnknown && d.acquisitions.Load() == 1 && !d.connected.Load() {
		if op, found := errors.AsType[*net.OpError](err); found && op.Op == "dial" {
			result.Execution = coreinvocation.FailureNotExecuted
		}
	}
	return result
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
		kind, evidence := httpFailure(matched.HTTPStatus())
		result.Kind = kind
		if result.Execution == coreinvocation.FailureUnknown {
			result.Execution = evidence
		}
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

// A final refusal settles this single exchange as failed. It does not prove
// that no request was sent. A timeout or gateway failure leaves dispatch open.
func httpFailure(status int) (modelprovider.FailureKind, coreinvocation.FailureKind) {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return modelprovider.InvalidCredentials, coreinvocation.FailureFailed
	case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
		return modelprovider.Timeout, coreinvocation.FailureUnknown
	case status == http.StatusTooManyRequests:
		return modelprovider.RateLimited, coreinvocation.FailureFailed
	case status >= http.StatusInternalServerError:
		return modelprovider.ProviderUnavailable, coreinvocation.FailureUnknown
	case status >= http.StatusBadRequest:
		return modelprovider.ProviderRejected, coreinvocation.FailureFailed
	default:
		return modelprovider.Internal, coreinvocation.FailureUnknown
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

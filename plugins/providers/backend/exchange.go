package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"iter"
	"math"
	"net"
	"net/http"
	"strconv"
	"time"

	framecall "github.com/Tangerg/frame/call"
	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"

	"github.com/Tangerg/flame/packages/go-sdk/httpresponse"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/modelprovider"
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"
	"github.com/Tangerg/flame/packages/go-sdk/scopewire"
)

func execute[P, R any](ctx context.Context, s *store, method string, command pluginmcp.Command[P], validate func(P) error, call func(context.Context, P) (R, func(), error)) (R, error) {
	var zero R
	input, err := command.RequestInput()
	if err != nil {
		return zero, err
	}
	var request P
	prepared, reply, err := pluginstorage.AdmitCommand(ctx, s.db, method, string(command.ID), input, func(context.Context) error {
		if err := json.Unmarshal(input.Bytes(), &request, json.RejectUnknownMembers(true)); err != nil {
			return err
		}
		if err := validate(request); err != nil {
			return &framecall.Refusal{Code: pluginmcp.InvalidInputCode, Message: "model provider: invalid request"}
		}
		return nil
	})
	if err != nil {
		return zero, err
	}
	if len(reply) != 0 {
		return pluginmcp.DecodeReply[R](reply)
	}
	if !prepared.NewlyAdmitted() {
		return zero, pluginstorage.ErrCommandUnconfirmed
	}
	result, release, err := call(ctx, request)
	if release != nil {
		defer release()
	}
	if err != nil {
		return zero, err
	}
	encoded, err := pluginmcp.EncodeReply(result, nil, nil)
	if err != nil {
		return zero, err
	}
	if err := prepared.SettleExternal(ctx, encoded.Bytes(), nil); err != nil {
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
	response, err := entry.chat.Call(ctx, request.Request.Clone())
	if err == nil && response == nil {
		err = errors.New("model provider: missing response")
	}
	return modelprovider.ChatResult{Response: response, Failure: failure(err)}, leave, nil
}

func (s *store) count(ctx context.Context, request modelprovider.ChatRequest) (modelprovider.TokenCount, func(), error) {
	entry, leave, err := s.acquire(ctx, request.Handle, chatClient)
	if err != nil {
		return modelprovider.TokenCount{Failure: notExecuted(err)}, nil, nil
	}
	if entry.count == nil || (request.Request.Options.Model != "" && request.Request.Options.Model != entry.modelID) {
		return modelprovider.TokenCount{Failure: notExecuted(errors.New("model provider: captured counter is unavailable"))}, leave, nil
	}
	count, err := entry.count.CountInputTokens(ctx, request.Request.Clone())
	if err == nil && count < 0 {
		err = errors.New("model provider: negative input count")
	}
	if err != nil {
		return modelprovider.TokenCount{Failure: failure(err)}, leave, nil
	}
	return modelprovider.TokenCount{Count: &count}, leave, nil
}

func (s *store) embed(ctx context.Context, request modelprovider.EmbeddingRequest) (modelprovider.EmbeddingResult, func(), error) {
	input, err := request.Native()
	if err != nil {
		return modelprovider.EmbeddingResult{Failure: notExecuted(err)}, nil, nil
	}
	entry, leave, err := s.acquire(ctx, request.Handle, embeddingClient)
	if err != nil {
		return modelprovider.EmbeddingResult{Failure: notExecuted(err)}, nil, nil
	}
	if input.Options.Model != entry.modelID {
		return modelprovider.EmbeddingResult{Failure: notExecuted(errors.New("model provider: captured model cannot change"))}, leave, nil
	}
	response, err := entry.embed.Call(ctx, input)
	result := modelprovider.EmbeddingResult{Failure: failure(err)}
	if response != nil {
		result.Response, err = json.Marshal(response)
		if err != nil {
			return modelprovider.EmbeddingResult{}, leave, err
		}
	} else if err == nil {
		result.Failure = failure(errors.New("model provider: missing embedding response"))
	}
	return result, leave, nil
}

func (s *store) stream(ctx context.Context, method string, command pluginmcp.Command[modelprovider.ChatRequest]) iter.Seq2[pluginmcp.StreamValue[scopewire.ResponseDelta, modelprovider.StreamReceipt], error] {
	return func(yield func(pluginmcp.StreamValue[scopewire.ResponseDelta, modelprovider.StreamReceipt], error) bool) {
		continuing := true
		emit := func(delta chat.ResponseDelta) bool {
			continuing = yield(pluginmcp.StreamChunk[modelprovider.StreamReceipt](scopewire.ResponseDelta(delta)), nil)
			return continuing
		}
		receipt, err := execute(ctx, s, method, command, modelprovider.ChatRequest.Validate, func(ctx context.Context, request modelprovider.ChatRequest) (modelprovider.StreamReceipt, func(), error) {
			entry, leave, err := s.acquire(ctx, request.Handle, chatClient)
			if err != nil {
				return modelprovider.StreamReceipt{Failure: notExecuted(err)}, nil, nil
			}
			if entry.stream == nil || (request.Request.Options.Model != "" && request.Request.Options.Model != entry.modelID) {
				return modelprovider.StreamReceipt{Failure: notExecuted(errors.New("model provider: captured stream is unavailable"))}, leave, nil
			}
			sequence := entry.stream.Stream(httpresponse.WithEventStream(ctx), request.Request.Clone())
			if sequence == nil {
				return modelprovider.StreamReceipt{Failure: failure(chat.ErrNilStream)}, leave, nil
			}
			response, err := chat.Collect(func(accept func(*chat.ResponseDelta, error) bool) {
				for delta, cause := range sequence {
					if !accept(delta, cause) || cause != nil {
						return
					}
					if !emit(*delta.Clone()) {
						accept(nil, context.Canceled)
						return
					}
				}
			})
			receipt, err := modelprovider.NewStreamReceipt(response, failure(err))
			return receipt, leave, err
		})
		if !continuing {
			return
		}
		if err != nil {
			yield(pluginmcp.StreamValue[scopewire.ResponseDelta, modelprovider.StreamReceipt]{}, err)
			return
		}
		yield(pluginmcp.StreamResult[scopewire.ResponseDelta](receipt), nil)
	}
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
		result.Kind = httpFailureKind(matched.HTTPStatus())
		if result.Kind == modelprovider.RateLimited || result.Kind == modelprovider.ProviderUnavailable {
			result.RetryAfterMillis = retryAfterMillis(matched.HTTPHeader(), time.Now())
		}
	case unreachable && network.Timeout():
		result.Kind = modelprovider.Timeout
	case unreachable:
		result.Kind = modelprovider.ProviderUnavailable
	}
	return result
}

func httpFailureKind(status int) modelprovider.FailureKind {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return modelprovider.InvalidCredentials
	case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
		return modelprovider.Timeout
	case status == http.StatusTooManyRequests:
		return modelprovider.RateLimited
	case status >= http.StatusInternalServerError:
		return modelprovider.ProviderUnavailable
	case status >= http.StatusBadRequest:
		return modelprovider.ProviderRejected
	default:
		return modelprovider.Internal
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

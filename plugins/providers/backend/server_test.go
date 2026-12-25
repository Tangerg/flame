package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/embedding"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

type providerBackend struct {
	service frame.Service
	exports map[string]frame.Service
	stop    func()
}

// openProvider prepares the production unit in this process over the private
// store under data.
func openProvider(t *testing.T, data string) providerBackend {
	t.Helper()
	store, err := openStore(t.Context(), filepath.Join(data, "providers.db"))
	if err != nil {
		t.Fatal(err)
	}
	unit, err := newUnit(store, nil)
	if err != nil {
		t.Fatal(err)
	}
	lifetime := frame.NewLifetime(t.Context())
	stop := sync.OnceFunc(func() {
		_, closeErr := lifetime.Close(context.Background())
		if err := errors.Join(closeErr, store.Close()); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(stop)
	prepared, err := unit.Open(t.Context(), backend.Setup{Lifetime: lifetime})
	if err != nil {
		t.Fatal(err)
	}
	return providerBackend{service: prepared.Exports[contribution], exports: prepared.Exports, stop: stop}
}

func providerContext(t *testing.T) context.Context {
	t.Helper()
	ctx, err := framecall.WithInvocation(t.Context(), framecall.Invocation{ID: "provider-test", Origin: extension.Automatic, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "providers"}})
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

func providerReceipt[P, R any](ctx context.Context, b providerBackend, method frame.TypedMethod[P, R], id string, input P) (R, bool, error) {
	var zero R
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		return zero, false, err
	}
	read, err := pluginsdk.ReceiptMethod()
	if err != nil {
		return zero, false, err
	}
	receipt, err := read.Query(ctx, b.exports[backend.ReceiptsExport], pluginsdk.ReceiptRequest{ID: pluginsdk.CommandID(id), Method: method.Method().Name(), InputDigest: admitted.Digest()})
	if err != nil || !receipt.HasReply() {
		return zero, receipt.HasReply(), err
	}
	value, err := pluginsdk.DecodeReply[R](receipt.Reply)
	return value, true, err
}

func openChat(t *testing.T, b providerBackend, provider, endpoint string) modelprovider.Chat {
	t.Helper()
	method, err := modelprovider.OpenChatMethod()
	if err != nil {
		t.Fatal(err)
	}
	value, err := method.Command(providerContext(t), b.service, "open", modelprovider.Open{Connection: modelprovider.Connection{Provider: provider, APIKey: "captured-key", BaseURL: endpoint}, Model: "model-test"})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func providerRequest(handle modelprovider.Handle) modelprovider.ChatRequest {
	return modelprovider.ChatRequest{Handle: handle, Request: chat.Request{Messages: []chat.Message{chat.NewUserMessage(chat.NewTextPart("question"))}, Options: chat.Options{MaxOutputTokens: new(int64(32))}}}
}

func writeChatReply(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = fmt.Fprint(w, "data: "+`{"id":"reply","model":"served-model","choices":[{"index":0,"delta":{"role":"assistant","content":"ans"}}]}`+"\n\n")
	_, _ = fmt.Fprint(w, "data: "+`{"id":"reply","model":"served-model","choices":[{"index":0,"delta":{"content":"wer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}`+"\n\ndata: [DONE]\n\n")
}

func TestProfilesOnlyPublishRequestedProviders(t *testing.T) {
	b := openProvider(t, t.TempDir())
	method, err := modelprovider.ProfilesMethod()
	if err != nil {
		t.Fatal(err)
	}
	id := string(providerOpenAICompatible)
	profiles, err := method.Query(providerContext(t), b.service, modelprovider.ProfilesRequest{Providers: []string{id, "unknown", id}})
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 1 || profiles[0].ID != id || profiles[0].ModelSource != modelprovider.EndpointModels {
		t.Fatalf("expected only the selected endpoint provider, got %d profiles", len(profiles))
	}
}

func TestOriginalChatOutcomesAndCredentialSnapshotSurviveRestart(t *testing.T) {
	for _, exchange := range []struct {
		name string
		// replyLost drops the connection after the upstream accepted the request.
		replyLost bool
	}{{name: "completed"}, {name: "reply-lost", replyLost: true}} {
		t.Run(exchange.name, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Header.Get("Authorization") != "Bearer captured-key" {
					t.Error("captured credential changed")
				}
				if exchange.replyLost {
					connection, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					_ = connection.Close()
					return
				}
				w.Header().Set("Content-Type", "application/json")
				writeChatReply(w)
			}))
			defer upstream.Close()
			data := t.TempDir()
			owner := openProvider(t, data)
			opened := openChat(t, owner, "openai-compatible", upstream.URL)
			if !opened.Streaming || opened.TokenCounting {
				t.Fatal("compatible provider invented or lost an optional capability")
			}
			owner.stop()
			owner = openProvider(t, data)
			method, err := modelprovider.CallMethod()
			if err != nil {
				t.Fatal(err)
			}
			request := providerRequest(opened.Handle)
			result, err := method.Command(providerContext(t), owner.service, "exchange", request)
			initialCalls := calls.Load()
			if err != nil || result.Validate() != nil || initialCalls == 0 || (!exchange.replyLost && initialCalls != 1) {
				t.Fatalf("provider exchange = %+v %v, calls=%d", result, err, calls.Load())
			}
			if !exchange.replyLost {
				if result.Failure != nil || result.Response.Metadata.Usage.InputTokens != 7 || result.Response.Metadata.Model != "served-model" {
					t.Fatalf("provider evidence lost: %+v", result)
				}
			} else if result.Failure == nil || result.Failure.Execution != coreinvocation.FailureUnknown {
				t.Fatalf("lost exchange became confirmed: %+v", result)
			}
			owner.stop()
			owner = openProvider(t, data)
			for range 2 {
				repeated, err := method.Command(providerContext(t), owner.service, "exchange", request)
				if err != nil || calls.Load() != initialCalls || (repeated.Failure == nil) != (result.Failure == nil) {
					t.Fatalf("receipt repeated provider work: %+v %v calls=%d", repeated, err, calls.Load())
				}
			}
			request.Request.Messages = []chat.Message{chat.NewUserMessage(chat.NewTextPart("different question"))}
			if _, err := method.Command(providerContext(t), owner.service, "exchange", request); err == nil || calls.Load() != initialCalls {
				t.Fatal("changed original request was dispatched")
			}
		})
	}
}

func TestDeepSeekRequestRefusalDoesNotReachProvider(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writeChatReply(w)
	}))
	defer upstream.Close()
	owner := openProvider(t, t.TempDir())
	handle := openChat(t, owner, "deepseek", upstream.URL)
	method, err := modelprovider.CallMethod()
	if err != nil {
		t.Fatal(err)
	}

	request := providerRequest(handle.Handle)
	// DeepSeek ignores a temperature while it thinks, so Scope refuses the request.
	request.Request.Options.Temperature = new(0.7)
	reply, err := method.Command(providerContext(t), owner.service, "unsupported-options", request)
	if err != nil || calls.Load() != 0 || reply.Failure == nil ||
		reply.Failure.Kind != modelprovider.ProviderRejected || reply.Failure.Execution != coreinvocation.FailureNotExecuted {
		t.Fatalf("request refusal: calls=%d failure=%+v err=%v", calls.Load(), reply.Failure, err)
	}
}

func TestProviderReceiptsOwnExactlyOneHTTPAttempt(t *testing.T) {
	for _, binding := range []struct {
		provider  string
		embedding bool
	}{
		{"anthropic", false}, {"anthropic-compatible", false}, {"openai", false},
		{"deepseek", false}, {"perplexity", false}, {"openai-compatible", false},
		{"azureopenai", false}, {"openai", true}, {"azureopenai", true},
		{"moonshot", false}, {"alibaba", false}, {"alibaba", true}, {"fireworks", false},
		{"groq", false}, {"huggingface", false}, {"minimax", false}, {"openrouter", false},
		{"together", false}, {"xai", false}, {"xiaomi", false}, {"zhipu", false}, {"zhipu", true},
	} {
		name := binding.provider
		if binding.embedding {
			name += "-embedding"
		}
		t.Run(name, func(t *testing.T) {
			var calls, status atomic.Int32
			const redirectedPath = "/redirected"
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				calls.Add(1)
				current := int(status.Load())
				if current == http.StatusOK || strings.HasPrefix(req.URL.Path, redirectedPath+"/") {
					writeProviderSuccess(w, req.URL.Path)
					return
				}
				if current == http.StatusTemporaryRedirect {
					w.Header().Set("Location", redirectedPath+req.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("retry-after-ms", "1")
				w.WriteHeader(current)
				_, _ = fmt.Fprint(w, `{"error":{"type":"overloaded_error","message":"try again"}}`)
			}))
			defer upstream.Close()
			owner := openProvider(t, t.TempDir())
			endpoint := upstream.URL
			if binding.provider == "azureopenai" {
				endpoint += azureAPIPath
			}
			ctx := providerContext(t)
			var exchange func(string) (*modelprovider.Failure, error)
			if binding.embedding {
				open, err := modelprovider.OpenEmbeddingMethod()
				if err != nil {
					t.Fatal(err)
				}
				handle, err := open.Command(ctx, owner.service, "open", modelprovider.Open{
					Connection: modelprovider.Connection{Provider: binding.provider, APIKey: "test-key", BaseURL: endpoint},
					Model:      "model-test",
				})
				if err != nil {
					t.Fatal(err)
				}
				method, err := modelprovider.EmbedMethod()
				if err != nil {
					t.Fatal(err)
				}
				input := embedding.Request{Texts: []string{"hello"}, Options: embedding.Options{Model: "model-test"}}
				exchange = func(id string) (*modelprovider.Failure, error) {
					reply, err := method.Command(ctx, owner.service, id, modelprovider.EmbeddingRequest{Handle: handle.Handle, Request: input})
					if err == nil && reply.Failure == nil {
						if err := reply.Response.ValidateFor(&input); err != nil {
							t.Fatal(err)
						}
						if !slices.Equal(reply.Response.Outputs[0].Embedding, []float64{1, 0}) {
							t.Fatalf("%s: unexpected embedding %v", id, reply.Response.Outputs[0].Embedding)
						}
					}
					return reply.Failure, err
				}
			} else {
				handle := openChat(t, owner, binding.provider, endpoint)
				method, err := modelprovider.CallMethod()
				if err != nil {
					t.Fatal(err)
				}
				exchange = func(id string) (*modelprovider.Failure, error) {
					reply, err := method.Command(ctx, owner.service, id, providerRequest(handle.Handle))
					return reply.Failure, err
				}
			}
			for _, outcome := range []struct {
				id        string
				status    int32
				failure   modelprovider.FailureKind
				execution coreinvocation.FailureKind
			}{
				{"rejected", http.StatusBadRequest, modelprovider.ProviderRejected, coreinvocation.FailureFailed},
				{"missing-model", http.StatusNotFound, modelprovider.ProviderRejected, coreinvocation.FailureFailed},
				{"unpaid", http.StatusPaymentRequired, modelprovider.InsufficientBalance, coreinvocation.FailureFailed},
				{"limited", http.StatusTooManyRequests, modelprovider.RateLimited, coreinvocation.FailureFailed},
				{"timeout", http.StatusRequestTimeout, modelprovider.Timeout, coreinvocation.FailureFailed},
				{"overloaded", http.StatusServiceUnavailable, modelprovider.ProviderUnavailable, coreinvocation.FailureFailed},
				{"redirected", http.StatusTemporaryRedirect, modelprovider.ProviderRejected, coreinvocation.FailureFailed},
				{"recovered", http.StatusOK, "", coreinvocation.FailureNone},
			} {
				status.Store(outcome.status)
				before := calls.Load()
				first, err := exchange(outcome.id)
				if err != nil || calls.Load() != before+1 ||
					(outcome.failure == "" && first != nil) || (outcome.failure != "" && (first == nil ||
					first.Kind != outcome.failure || first.Execution != outcome.execution)) {
					t.Fatalf("%s: %d requests, failure=%+v, error=%v", outcome.id, calls.Load()-before, first, err)
				}
				replay, err := exchange(outcome.id)
				if err != nil || calls.Load() != before+1 || (replay == nil) != (first == nil) || (first != nil && *replay != *first) {
					t.Fatalf("%s receipt replay: %d requests, failure=%+v, error=%v", outcome.id, calls.Load()-before, replay, err)
				}
			}
		})
	}
}

func writeProviderSuccess(w http.ResponseWriter, path string) {
	switch {
	case strings.HasSuffix(path, "/embeddings"):
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"model":"model-test","object":"list","data":[{"index":0,"object":"embedding","embedding":[1,0]}],"usage":{"prompt_tokens":1,"total_tokens":1}}`)
	case strings.HasSuffix(path, "/messages"):
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range []struct{ kind, data string }{
			{"message_start", `{"type":"message_start","message":{"id":"reply","type":"message","role":"assistant","model":"model-test","content":[],"usage":{"input_tokens":1,"output_tokens":0}}}`},
			{"content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`},
			{"content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"answer"}}`},
			{"content_block_stop", `{"type":"content_block_stop","index":0}`},
			{"message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`},
			{"message_stop", `{"type":"message_stop"}`},
		} {
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.kind, event.data)
		}
	case strings.HasSuffix(path, "/responses"):
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "event: response.output_text.delta\ndata: "+`{"type":"response.output_text.delta","item_id":"msg","output_index":0,"content_index":0,"delta":"answer"}`+"\n\nevent: response.completed\ndata: "+`{"type":"response.completed","response":{"id":"reply","model":"model-test","status":"completed","output":[{"id":"msg","type":"message","role":"assistant","content":[{"type":"output_text","text":"answer"}]}]}}`+"\n\n")
	default:
		writeChatReply(w)
	}
}

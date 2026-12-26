package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/embedding"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

// openProvider prepares the production unit in this process.
func openProvider(t *testing.T) frame.Service {
	t.Helper()
	unit, err := newUnit(gateway{http: newModelHTTPClient()})
	if err != nil {
		t.Fatal(err)
	}
	lifetime := frame.NewLifetime(t.Context())
	t.Cleanup(func() {
		if _, err := lifetime.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	prepared, err := unit.Open(t.Context(), backend.Setup{Lifetime: lifetime})
	if err != nil {
		t.Fatal(err)
	}
	return prepared.Exports[contribution]
}

func providerContext(t *testing.T) context.Context {
	t.Helper()
	ctx, err := framecall.WithInvocation(t.Context(), framecall.Invocation{ID: "provider-test", Origin: extension.Automatic, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "providers"}})
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

func providerConnection(provider, endpoint string) modelprovider.Connection {
	return modelprovider.Connection{Provider: provider, APIKey: "test-key", BaseURL: endpoint}
}

func providerRequest(provider, endpoint string) modelprovider.ChatRequest {
	return modelprovider.ChatRequest{Connection: providerConnection(provider, endpoint), Request: chat.Request{
		Messages: []chat.Message{chat.NewUserMessage(chat.NewTextPart("question"))},
		Options:  chat.Options{Model: "model-test", MaxOutputTokens: new(int64(32))},
	}}
}

// answer runs one exchange and holds the response against its receipt.
func answer(t *testing.T, service frame.Service, id string, request modelprovider.ChatRequest) (*chat.Response, *modelprovider.Failure) {
	t.Helper()
	method, err := modelprovider.StreamMethod()
	if err != nil {
		t.Fatal(err)
	}
	var received chat.ResponseAccumulator
	receipt, err := method.Command(providerContext(t), service, id, request, func(_ context.Context, delta chat.ResponseDelta) error {
		return received.Add(&delta)
	})
	if err != nil {
		t.Fatal(err)
	}
	var response *chat.Response
	if receipt.Failure == nil {
		if response, err = received.Response(); err != nil {
			t.Fatal(err)
		}
	}
	if err := receipt.VerifyResponse(response); err != nil {
		t.Fatal(err)
	}
	return response, receipt.Failure
}

func writeChatReply(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = fmt.Fprint(w, "data: "+`{"id":"reply","model":"served-model","choices":[{"index":0,"delta":{"role":"assistant","content":"ans"}}]}`+"\n\n")
	_, _ = fmt.Fprint(w, "data: "+`{"id":"reply","model":"served-model","choices":[{"index":0,"delta":{"content":"wer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}`+"\n\ndata: [DONE]\n\n")
}

func TestProfilesOnlyPublishRequestedProviders(t *testing.T) {
	service := openProvider(t)
	method, err := modelprovider.ProfilesMethod()
	if err != nil {
		t.Fatal(err)
	}
	id := string(providerOpenAICompatible)
	profiles, err := method.Query(providerContext(t), service, modelprovider.ProfilesRequest{Providers: []string{id, "unknown", id}})
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 1 || profiles[0].ID != id || profiles[0].ModelSource != modelprovider.EndpointModels {
		t.Fatalf("expected only the selected endpoint provider, got %d profiles", len(profiles))
	}
}

func TestALostReplyStaysUnknown(t *testing.T) {
	for _, exchange := range []struct {
		name string
		// replyLost drops the connection after the upstream accepted the request.
		replyLost bool
	}{{name: "completed"}, {name: "reply-lost", replyLost: true}} {
		t.Run(exchange.name, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Header.Get("Authorization") != "Bearer test-key" {
					t.Error("the exchange used another credential")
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
				writeChatReply(w)
			}))
			defer upstream.Close()
			response, failure := answer(t, openProvider(t), "exchange", providerRequest("openai-compatible", upstream.URL))
			if initial := calls.Load(); initial == 0 || !exchange.replyLost && initial != 1 {
				t.Fatalf("the provider received %d requests", initial)
			}
			if !exchange.replyLost {
				if failure != nil || response.Metadata.Usage.InputTokens != 7 || response.Metadata.Model != "served-model" {
					t.Fatalf("provider evidence lost: %+v, %+v", response, failure)
				}
			} else if failure == nil || failure.Execution != coreinvocation.FailureUnknown {
				t.Fatalf("lost exchange became confirmed: %+v", failure)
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
	request := providerRequest("deepseek", upstream.URL)
	// DeepSeek ignores a temperature while it thinks, so Scope refuses the request.
	request.Request.Options.Temperature = new(0.7)
	_, failure := answer(t, openProvider(t), "unsupported-options", request)
	if calls.Load() != 0 || failure == nil ||
		failure.Kind != modelprovider.ProviderRejected || failure.Execution != coreinvocation.FailureNotExecuted {
		t.Fatalf("request refusal: calls=%d failure=%+v", calls.Load(), failure)
	}
}

func TestAModelExchangeMakesExactlyOneHTTPAttempt(t *testing.T) {
	for _, binding := range []struct {
		provider  string
		embedding bool
	}{
		{"anthropic", false}, {"anthropic-compatible", false}, {"openai", false},
		{"deepseek", false}, {"perplexity", false}, {"openai-compatible", false},
		{"azureopenai", false}, {"openai", true}, {"azureopenai", true},
		{"google", false}, {"google", true}, {"mistral", false}, {"mistral", true},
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
			service := openProvider(t)
			endpoint := upstream.URL
			if binding.provider == "azureopenai" {
				endpoint += azureAPIPath
			}
			exchange := func(id string) *modelprovider.Failure {
				_, failure := answer(t, service, id, providerRequest(binding.provider, endpoint))
				return failure
			}
			if binding.embedding {
				method, err := modelprovider.EmbedMethod()
				if err != nil {
					t.Fatal(err)
				}
				input := embedding.Request{Texts: []string{"hello"}, Options: embedding.Options{Model: "model-test"}}
				exchange = func(id string) *modelprovider.Failure {
					reply, err := method.Command(providerContext(t), service, id, modelprovider.EmbeddingRequest{Connection: providerConnection(binding.provider, endpoint), Request: input})
					if err != nil {
						t.Fatal(err)
					}
					if reply.Failure == nil {
						if err := errors.Join(reply.Validate(), reply.Response.ValidateFor(&input)); err != nil {
							t.Fatal(err)
						}
						if !slices.Equal(reply.Response.Outputs[0].Embedding, []float64{1, 0}) {
							t.Fatalf("%s: unexpected embedding %v", id, reply.Response.Outputs[0].Embedding)
						}
					}
					return reply.Failure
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
				failure := exchange(outcome.id)
				if calls.Load() != before+1 ||
					(outcome.failure == "" && failure != nil) || (outcome.failure != "" && (failure == nil ||
					failure.Kind != outcome.failure || failure.Execution != outcome.execution)) {
					t.Fatalf("%s: %d requests, failure=%+v", outcome.id, calls.Load()-before, failure)
				}
			}
		})
	}
}

func writeProviderSuccess(w http.ResponseWriter, path string) {
	switch {
	case strings.HasSuffix(path, ":streamGenerateContent"):
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: "+`{"responseId":"reply","modelVersion":"model-test","candidates":[{"index":0,"content":{"role":"model","parts":[{"text":"answer"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1,"totalTokenCount":2}}`+"\n\n")
	case strings.HasSuffix(path, ":batchEmbedContents"):
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"embeddings":[{"values":[1,0]}]}`)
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

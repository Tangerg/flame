package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/modelprovider"
	pluginprocess "github.com/Tangerg/flame/packages/go-sdk/plugin/process"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

func buildProviderBackend(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "providers")
	command := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-o", binary, ".")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build provider backend: %v: %s", err, output)
	}
	return binary
}

func startProvider(t *testing.T, binary, data string) (*sdk.ClientSession, *exec.Cmd) {
	t.Helper()
	client, err := pluginmcp.NewProcessClient()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(binary)
	command.Env = []string{pluginprocess.DataVariable + "=" + data}
	session, err := client.Connect(t.Context(), &sdk.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return session, command
}

func connectProvider(t *testing.T, binary, data string) (*sdk.ClientSession, func()) {
	t.Helper()
	session, _ := startProvider(t, binary, data)
	release := sync.OnceFunc(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(release)
	return session, release
}

func providerContext(t *testing.T) context.Context {
	t.Helper()
	ctx, err := pluginmcp.WithInvocation(t.Context(), framecall.Invocation{ID: "provider-test", Origin: extension.Automatic, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "providers"}})
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

func providerMethod[P, R any](t *testing.T, session *sdk.ClientSession, method *pluginmcp.Method[P, R]) *pluginmcp.BoundMethod[P, R] {
	t.Helper()
	contract, err := modelprovider.Contract()
	if err != nil {
		t.Fatal(err)
	}
	capability, err := pluginmcp.NewCapabilityBinding(session, "model-provider", contract)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := method.Bind(capability)
	if err != nil {
		t.Fatal(err)
	}
	return bound
}

func openChat(t *testing.T, session *sdk.ClientSession, provider, endpoint string) modelprovider.Chat {
	t.Helper()
	method, err := modelprovider.OpenChatMethod()
	if err != nil {
		t.Fatal(err)
	}
	value, err := providerMethod(t, session, method).CallCommand(providerContext(t), "open", modelprovider.Open{Connection: modelprovider.Connection{Provider: provider, APIKey: "captured-key", BaseURL: endpoint}, Model: "model-test"})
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

func TestOriginalChatOutcomesAndCredentialSnapshotSurviveRestart(t *testing.T) {
	binary := buildProviderBackend(t)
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
			session, stop := connectProvider(t, binary, data)
			opened := openChat(t, session, "openai-compatible", upstream.URL)
			if !opened.Streaming || opened.TokenCounting {
				t.Fatal("compatible provider invented or lost an optional capability")
			}
			stop()
			session, stop = connectProvider(t, binary, data)
			method, err := modelprovider.CallMethod()
			if err != nil {
				t.Fatal(err)
			}
			request := providerRequest(opened.Handle)
			result, err := providerMethod(t, session, method).CallCommand(providerContext(t), "exchange", request)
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
			stop()
			session, _ = connectProvider(t, binary, data)
			for range 2 {
				repeated, err := providerMethod(t, session, method).CallCommand(providerContext(t), "exchange", request)
				if err != nil || calls.Load() != initialCalls || (repeated.Failure == nil) != (result.Failure == nil) {
					t.Fatalf("receipt repeated provider work: %+v %v calls=%d", repeated, err, calls.Load())
				}
			}
			request.Request.Messages = []chat.Message{chat.NewUserMessage(chat.NewTextPart("different question"))}
			if _, err := providerMethod(t, session, method).CallCommand(providerContext(t), "exchange", request); err == nil || calls.Load() != initialCalls {
				t.Fatal("changed original request was dispatched")
			}
		})
	}
}

func TestProviderReceiptsOwnExactlyOneHTTPAttempt(t *testing.T) {
	binary := buildProviderBackend(t)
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
			session, _ := connectProvider(t, binary, t.TempDir())
			endpoint := upstream.URL
			if binding.provider == "azureopenai" {
				endpoint += azureAPIPath
			}
			ctx := providerContext(t)
			var exchange func(pluginmcp.CommandID) (*modelprovider.Failure, error)
			if binding.embedding {
				open, err := modelprovider.OpenEmbeddingMethod()
				if err != nil {
					t.Fatal(err)
				}
				handle, err := providerMethod(t, session, open).CallCommand(ctx, "open", modelprovider.Open{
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
				operation := providerMethod(t, session, method)
				exchange = func(id pluginmcp.CommandID) (*modelprovider.Failure, error) {
					reply, err := operation.CallCommand(ctx, id, modelprovider.EmbeddingRequest{Handle: handle.Handle, Request: []byte(`{"texts":["hello"],"options":{"model":"model-test"}}`)})
					return reply.Failure, err
				}
			} else {
				handle := openChat(t, session, binding.provider, endpoint)
				method, err := modelprovider.CallMethod()
				if err != nil {
					t.Fatal(err)
				}
				operation := providerMethod(t, session, method)
				exchange = func(id pluginmcp.CommandID) (*modelprovider.Failure, error) {
					reply, err := operation.CallCommand(ctx, id, providerRequest(handle.Handle))
					return reply.Failure, err
				}
			}
			for _, outcome := range []struct {
				id      pluginmcp.CommandID
				status  int32
				failure modelprovider.FailureKind
			}{
				{"limited", http.StatusTooManyRequests, modelprovider.RateLimited},
				{"overloaded", http.StatusServiceUnavailable, modelprovider.ProviderUnavailable},
				{"redirected", http.StatusTemporaryRedirect, modelprovider.ProviderRejected},
				{"recovered", http.StatusOK, ""},
			} {
				status.Store(outcome.status)
				before := calls.Load()
				first, err := exchange(outcome.id)
				if err != nil || calls.Load() != before+1 ||
					(outcome.failure == "" && first != nil) || (outcome.failure != "" && (first == nil || first.Kind != outcome.failure)) {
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

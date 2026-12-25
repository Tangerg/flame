package bootstrap

import (
	json "encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestInstalledModelObserverPreservesExecutionEvidence(t *testing.T) {
	const (
		beforeCall     = "before"
		afterCall      = "after"
		providerAnswer = "Original Provider Answer"
		providerID     = "openai"
		modelID        = "gpt-5.6-sol"
	)
	type scenario struct {
		name         string
		params       *protocol.RunOptions
		refusedPhase string
		lostResponse bool
		outcome      runoutcome.Kind
		call         protocol.ModelCallState
	}
	var active atomic.Pointer[scenario]
	active.Store(new(scenario))
	var generations atomic.Int32
	completion := fmt.Sprintf(`{"id":"original-response","model":%q,"status":"completed","output":[{"type":"message","id":"message","role":"assistant","content":[{"type":"output_text","text":%q}]}],"usage":{"input_tokens":7,"output_tokens":3}}`, modelID, providerAnswer)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch {
		case strings.HasSuffix(request.URL.Path, "/responses/input_tokens"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"object":"response.input_tokens","input_tokens":16}`)
		case strings.HasSuffix(request.URL.Path, "/responses"):
			generations.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			if active.Load().lostResponse {
				w.WriteHeader(http.StatusOK)
				return
			}
			delta := fmt.Sprintf(`{"type":"response.output_text.delta","item_id":"message","output_index":0,"content_index":0,"delta":%q}`, providerAnswer)
			_, _ = fmt.Fprintf(w, "data: %s\n\ndata: {\"type\":\"response.completed\",\"response\":%s}\n\n", delta, completion)
		default:
			http.NotFound(w, request)
		}
	}))
	t.Cleanup(upstream.Close)

	unary, err := pluginsdk.ModelObserverCallMethod()
	if err != nil {
		t.Fatal(err)
	}
	unaryName := unary.Method().Name()
	var before, after, unaryObservations atomic.Int32
	trace := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		var observed struct {
			Phase  string `json:"phase"`
			Method string `json:"method"`
		}
		if err := json.UnmarshalRead(request.Body, &observed); err != nil {
			t.Error(err)
			http.Error(w, "invalid trace", http.StatusBadRequest)
			return
		}
		switch observed.Phase {
		case beforeCall:
			before.Add(1)
			if observed.Method == unaryName {
				unaryObservations.Add(1)
			}
		case afterCall:
			after.Add(1)
		default:
			t.Errorf("unexpected observer phase %q", observed.Phase)
		}
		if observed.Phase == active.Load().refusedPhase {
			http.Error(w, "observation refused", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(trace.Close)

	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(providerID, modelID)
	runtime := poMCPOpen(t, cfg)
	activateModelProviders(runtime)
	runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(runtime, providerID).Version,
		Provider:   providerID,
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, fixtureCommandKey("configure-provider"))
	contract, err := pluginsdk.ModelObserverContract()
	if err != nil {
		t.Fatal(err)
	}
	observer := installCallContributor(t, runtime, fixturePath("call-contributor"), "outer", trace.URL, contract)
	runtime.must(delivery.BindingsCompose, runtime.compose(contract.Config().Reference, observer.source("contributor")), fixtureCommandKey("observe-model-call"))

	for _, test := range []scenario{
		{name: "provider refused before dispatch", params: &protocol.RunOptions{RunSettings: protocol.RunSettings{GenerationParams: protocol.GenerationParams{Stop: []string{"end"}}}}, outcome: runoutcome.Failed},
		{name: "observer refused before continuation", refusedPhase: beforeCall, outcome: runoutcome.Failed},
		{name: "generation observed", call: protocol.ModelCallCompleted, outcome: runoutcome.Completed},
		{name: "completion acknowledgement failed", refusedPhase: afterCall, call: protocol.ModelCallCompleted, outcome: runoutcome.Failed},
		{name: "provider response and acknowledgement lost", refusedPhase: afterCall, lostResponse: true, call: protocol.ModelCallUnknown, outcome: runoutcome.Failed},
	} {
		t.Run(test.name, func(t *testing.T) {
			active.Store(&test)
			ctx := t.Context()
			session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: test.name}})
			if err != nil {
				t.Fatal(err)
			}
			started, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Answer the question."}}, test.params)
			if err != nil {
				t.Fatal(err)
			}
			awaitBoundary(t, events, "observed model call to settle")
			settled, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
			if err != nil || settled.Run.Outcome == nil || settled.Run.Outcome.Kind != test.outcome {
				t.Fatalf("Run = %+v, %v, want %s", settled, err, test.outcome)
			}
			var wantCalls, wantAfter int
			if test.call != "" {
				wantCalls = 1
			}
			if test.refusedPhase != beforeCall {
				wantAfter = 1
			}
			if observedBefore, observedAfter, dispatched := before.Swap(0), after.Swap(0), generations.Swap(0); observedBefore != 1 || observedAfter != int32(wantAfter) || dispatched != int32(wantCalls) {
				t.Fatalf("observer before=%d after=%d, upstream generations=%d", observedBefore, observedAfter, dispatched)
			}
			calls := runtime.api.modelCalls(t, started.SessionKey, started.RunID)
			if len(calls) != wantCalls || settled.Usage.Calls != int64(wantCalls) {
				t.Fatalf("model calls = %+v, usage = %+v, want %d", calls, settled.Usage, wantCalls)
			}
			if wantCalls == 1 && calls[0].State != test.call {
				t.Fatalf("model call = %+v, want %s", calls[0], test.call)
			}
			if test.call == protocol.ModelCallCompleted {
				call := calls[0]
				if call.Tokens == nil || call.Tokens.Input != "7" || call.Tokens.Output != "3" || call.Response == nil {
					t.Fatalf("model call lost its answer or usage: %+v", call)
				}
				answer, err := runtime.Endpoint().ReadContent(ctx, call.Response.Ref)
				if err != nil || protocol.ContentDigest(answer.Data) != call.Response.SHA256 || !strings.Contains(string(answer.Data), providerAnswer) {
					t.Fatalf("recorded answer = %s, %v", answer.Data, err)
				}
			}
		})
	}
	t.Run("unary title uses the captured response", func(t *testing.T) {
		activateSessionTitles(runtime)
		active.Store(new(scenario))
		ctx := t.Context()
		if _, err := selectModelRole(ctx, runtime.Endpoint(), protocol.RoleUtility, protocol.SessionModel{Provider: providerID, Model: modelID}, "utility-title-selection"); err != nil {
			t.Fatal(err)
		}
		session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{})
		if err != nil {
			t.Fatal(err)
		}
		_, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Ask for a title."}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitBoundary(t, events, "original model call to settle")
		if err := runtime.lifetime.runEffectTasks.Drain(ctx); err != nil {
			t.Fatal(err)
		}
		titled, err := runtime.api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: session.ID})
		if err != nil || titled.Title != providerAnswer {
			t.Fatalf("generated Session title = %+v, %v, want %q", titled, err, providerAnswer)
		}
		if unaryObservations.Load() != 1 || generations.Load() != 2 || before.Load() != 2 || after.Load() != 2 {
			t.Fatalf("observed title: unary observers=%d provider generations=%d before=%d after=%d", unaryObservations.Load(), generations.Load(), before.Load(), after.Load())
		}
	})
}

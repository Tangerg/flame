package bootstrap

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func activateModelProviders(r *poMCPRuntime) *installedFixture {
	r.t.Helper()
	installed := r.installAndInspect(filepath.Join(firstPartyPackages, "providers"), fixtureCommandKey("provider-install"))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("provider-enable"))
	installed = r.pluginInstallation(installed.ID)
	for _, contribution := range installed.Details.Contributions {
		for i, role := range contribution.Roles {
			r.must(delivery.BindingsChoose, r.choose(role, installed.ID, contribution.ID), fixtureCommandKey(fmt.Sprintf("select-model-provider-%s-%d", installed.ID, i)))
		}
	}
	return installed
}

func TestInstalledModelProviderAbsenceAndDisablementLeaveManagementAvailable(t *testing.T) {
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	r := poMCPOpen(t, cfg)
	empty := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "needs a provider"}}, fixtureCommandKey("without-provider")).(*protocol.SessionInfo)
	start := protocol.StartRunRequest{Target: existingTarget(empty), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Use the configured provider."}}}
	r.mustFail(delivery.RunsStart, start, "start-without-provider", protocol.ErrModelUnavailable)
	installed := activateModelProviders(r)
	historical := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "historical session"}}, fixtureCommandKey("with-provider")).(*protocol.SessionInfo)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable-provider"))
	start.Target = existingTarget(historical)
	r.mustFail(delivery.RunsStart, start, "start-without-enabled-provider", protocol.ErrModelUnavailable)
	page := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.SessionCard])
	expected := map[string]string{empty.ID: empty.Title, historical.ID: historical.Title}
	for _, current := range page.Data {
		if title, found := expected[current.ID]; !found || current.Title != title || current.LastActivityAt != current.CreatedAt {
			t.Fatalf("rejected opening changed history: %+v", current)
		}
		delete(expected, current.ID)
	}
	if len(expected) != 0 {
		t.Fatalf("provider withdrawal removed sessions: %v", expected)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("enable-provider-again"))
	r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "enabled again"}}, "with-reenabled-provider")
}

func TestInstalledModelProviderRestartsWaitingRunWithOriginalCredentialsAndEndpoint(t *testing.T) {
	var calls atomic.Int32
	original := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer original-key" {
			t.Error("waiting model changed its credential snapshot")
		}
		if !strings.HasSuffix(request.URL.Path, "/chat/completions") {
			http.NotFound(w, request)
			return
		}
		var input struct {
			Model string `json:"model"`
		}
		if err := json.UnmarshalRead(request.Body, &input); err != nil || input.Model != "frozen-model" {
			t.Errorf("captured identity changed: %s %v", input.Model, err)
		}
		delta := map[string]any{"role": "assistant", "content": "finished with original provider"}
		finish := "stop"
		if calls.Add(1) == 1 {
			delta = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "original-question", "type": "function", "function": map[string]string{"name": "ask_user", "arguments": `{"questions":[{"question":"Continue with the original model?"}]}`}}}}
			finish = "tool_calls"
		}
		frame := map[string]any{"id": "original-response", "model": "served-frozen-model", "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}, "usage": map[string]int{"prompt_tokens": 5, "completion_tokens": 2, "total_tokens": 7}}
		encoded, err := json.Marshal(frame)
		if err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", encoded)
	}))
	t.Cleanup(original.Close)
	var replacementCalls atomic.Int32
	replacement := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		replacementCalls.Add(1)
		http.Error(w, "unexpected replacement provider", 500)
	}))
	t.Cleanup(replacement.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection("openai-compatible", "frozen-model")
	cfg.approvalMode = approval.ModeYolo
	cfg.maintenance = noMaintenance{}
	r := poMCPOpen(t, cfg)
	installed := activateModelProviders(r)
	configure := func(endpoint, key, command string) {
		r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(r, "openai-compatible").Version, Provider: "openai-compatible", BaseURL: protocol.Set(endpoint), Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: &key}}, command)
	}
	configure(original.URL, "original-key", fixtureCommandKey("configure-original"))
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "original provider"}}, fixtureCommandKey("create-original")).(*protocol.SessionInfo)
	runID := r.runText(session.ID, "ask before continuing", fixtureCommandKey("start-original"))
	waiting := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
	if waiting.Status != protocol.RunStatusWaiting || calls.Load() != 1 {
		t.Fatalf("run did not retain its original wait: %+v calls=%d", waiting, calls.Load())
	}
	blocked := r.Endpoint().Invoke(t.Context(), delivery.PluginsUninstall, r.uninstall(installed.ID), protocol.CommandOptions{IdempotencyKey: "remove-captured-provider"})
	if !errors.Is(blocked.Failure, protocol.ErrPluginInUse) {
		t.Fatalf("waiting provider was not retained: %v", blocked.Failure)
	}
	configure(replacement.URL, "replacement-key", "change-current-provider")
	r = reopenPluginRuntime(t, r, &cfg)
	if _, err := r.application.delivery.Models.ListProviders(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
	pending := r.pendingRequest(runID, protocol.RequestQuestion)
	r.respond(replyTo(pending, "Yes"), fixtureCommandKey("resume-original"))
	finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
	if finished.Status != protocol.RunStatusFinished || finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed || calls.Load() != 2 || replacementCalls.Load() != 0 {
		t.Fatalf("original provider was replaced or repeated: %+v original=%d replacement=%d", finished, calls.Load(), replacementCalls.Load())
	}
}

func TestSelectedModelAdaptersCoexistPerProvider(t *testing.T) {
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	r := poMCPOpen(t, cfg)
	first := activateModelProviders(r)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Work with the available provider"}}, fixtureCommandKey("provider-session")).(*protocol.SessionInfo)
	other := r.installAndInspect(filepath.Join(firstPartyPackages, "providers"), fixtureCommandKey("other-install"))
	r.must(delivery.PluginsSetEnablement, r.enablement(other.ID, true), fixtureCommandKey("other-enable"))
	r.must(delivery.BindingsChoose, r.choose(extension.ModelProviderRole("openai"), other.ID, "model-provider"), fixtureCommandKey("other-openai"))
	r.must(delivery.PluginsSetEnablement, r.enablement(first.ID, false), fixtureCommandKey("withdraw-first"))
	result := r.must("providers.list", protocol.ListProvidersRequest{}, "").(*protocol.Page[protocol.Provider])
	var available []protocol.Provider
	for _, entry := range result.Data {
		if entry.Profile != nil {
			available = append(available, entry)
		} else if entry.Configured {
			t.Fatalf("withdrawn provider reported ready: %s", entry.ID)
		}
	}
	if len(available) != 1 || available[0].ID != "openai" || available[0].Profile.Source.InstallationID != other.ID {
		t.Fatalf("available providers after withdrawal = %+v", result.Data)
	}
	upstream := httptest.NewServer(http.HandlerFunc(serveCompletedResponses))
	t.Cleanup(upstream.Close)
	r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(r, "openai").Version,
		Provider:   "openai",
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, "configure-available-provider")
	memory := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	ctx := t.Context()
	started, events, err := r.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Finish this run."}}, &protocol.RunOptions{Model: &protocol.SessionModel{Provider: "openai", Model: completedResponsesModel}})
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "Run with the utility provider withdrawn")
	finished, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, started.RunID))
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run using the available provider = %+v, %v", finished, err)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(memory.ID, false), "disable-before-uninstall")
	r.must(delivery.PluginsUninstall, r.retiredInstallation(memory.ID), "remove-memory-after-run")
}

func TestModelEndpointAccountingFollowsDispatchEvidence(t *testing.T) {
	var exchanges atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch {
		case strings.HasSuffix(request.URL.Path, "/responses/input_tokens"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"object":"response.input_tokens","input_tokens":16}`)
		case strings.HasSuffix(request.URL.Path, "/responses"):
			exchanges.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, request)
		}
	}))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection("openai", "gpt-5.6-sol")
	cfg.maintenance = noMaintenance{}
	runtime := poMCPOpen(t, cfg)
	activateModelProviders(runtime)
	runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(runtime, "openai").Version,
		Provider:   "openai",
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, fixtureCommandKey("configure-provider"))

	for _, test := range []struct {
		name      string
		params    *protocol.RunOptions
		wantSteps int
	}{
		{name: "preparation refused", params: &protocol.RunOptions{RunSettings: protocol.RunSettings{GenerationParams: protocol.GenerationParams{Stop: []string{"end"}}}}},
		{name: "dispatched without a response", wantSteps: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			wantDispatch := test.wantSteps != 0
			priorExchanges := exchanges.Load()
			session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: test.name}})
			if err != nil {
				t.Fatal(err)
			}
			started, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Answer the question."}}, test.params)
			if err != nil {
				t.Fatal(err)
			}
			current := awaitBoundary(t, events, "model exchange to settle").Info.Current
			if len(current.Unresolved) != 0 || !current.Start.Allowed {
				t.Fatalf("a model call without a response holds the session: %+v, start = %+v", current.Unresolved, current.Start)
			}
			settled, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
			if err != nil || settled.Run.Status != protocol.RunStatusFinished || settled.Run.Outcome == nil || settled.Run.Outcome.Kind != runoutcome.Failed {
				t.Fatalf("Run = %+v, %v, want failed", settled, err)
			}
			if settled.Steps != test.wantSteps {
				t.Fatalf("Run metrics = %+v, want %d steps", settled, test.wantSteps)
			}
			calls, err := runtime.api.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", protocol.ListInvocationsRequest{SessionKey: started.SessionKey, RunID: started.RunID})
			if err != nil || len(calls.Data) != 1 || calls.Data[0].State != protocol.ModelInvocationFailed {
				t.Fatalf("logical Model calls = %+v, %v, want one failed call", calls, err)
			}
			endpoints, err := runtime.api.query[*protocol.Page[protocol.Attempt]](ctx, "invocations.attempts", protocol.ListAttemptsRequest{CallID: calls.Data[0].ID})
			if err != nil || len(endpoints.Data) != test.wantSteps {
				t.Fatalf("physical endpoints = %+v, %v, want %d", endpoints, err, test.wantSteps)
			}
			if wantDispatch && endpoints.Data[0].State != protocol.AttemptUnknown {
				t.Fatalf("unconfirmed physical endpoint = %+v", endpoints.Data[0])
			}
			if dispatched := exchanges.Load() > priorExchanges; dispatched != wantDispatch {
				t.Fatalf("upstream received a generation request = %t, want %t", dispatched, wantDispatch)
			}
		})
	}
}

func TestFailedModelCallLeavesTheSessionReady(t *testing.T) {
	var respond http.HandlerFunc
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) { respond(w, request) }))
	t.Cleanup(upstream.Close)
	refuse := func(status int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "not now", status) }
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection("openai", completedResponsesModel)
	cfg.maintenance = noMaintenance{}
	r := poMCPOpen(t, cfg)
	activateModelProviders(r)
	r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(r, "openai").Version,
		Provider:   "openai",
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, fixtureCommandKey("configure-provider"))

	for _, test := range []struct {
		name    string
		respond http.HandlerFunc
		problem string
	}{
		{name: "unavailable", respond: refuse(http.StatusServiceUnavailable), problem: protocol.ProblemProviderUnavailable},
		{name: "gateway timeout", respond: refuse(http.StatusGatewayTimeout), problem: protocol.ProblemTimeout},
		{name: "failure stated in the stream", problem: protocol.ProblemProviderUnavailable, respond: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "data: %s\n\n", `{"type":"response.failed","response":{"id":"response","status":"failed","error":{"code":"server_error","message":"overloaded"}}}`)
		}},
		{name: "connection lost during the reply", problem: protocol.ProblemReplyInterrupted, respond: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "data: %s\n\n", `{"type":"response.created","response":{"id":"response","status":"in_progress"}}`)
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}},
		{name: "no connection", problem: protocol.ProblemProviderUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			if respond = test.respond; respond == nil {
				upstream.Close()
			}
			ctx := t.Context()
			session, err := r.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: test.name}})
			if err != nil {
				t.Fatal(err)
			}
			_, events, err := r.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Answer the question."}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			current := awaitBoundary(t, events, test.name).Info.Current
			if current.Latest == nil || current.Latest.Outcome == nil {
				t.Fatalf("Run did not settle: %+v", current)
			}
			outcome := current.Latest.Outcome
			if outcome.Kind != runoutcome.Failed || outcome.Problem == nil || outcome.Problem.Code != test.problem {
				t.Fatalf("Run outcome = %+v, want failure %s", outcome, test.problem)
			}
			if len(current.Unresolved) != 0 || !current.Start.Allowed {
				t.Fatalf("a failed model call blocked the session: %+v, start = %+v", outcome, current.Start)
			}
		})
	}
}

func TestInstalledModelStreamRequiresMatchingReceipt(t *testing.T) {
	const providerID = "openai-compatible"
	stream, err := modelprovider.StreamMethod()
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := modelprovider.NewStreamReceipt(completedTextResponse("different response"), nil)
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	source, replyFile := probeFirstParty(t, "providers", messageFault{method: stream.Method().Name(), mode: "replace-response"})
	if err := os.WriteFile(replyFile, replacement, 0600); err != nil {
		t.Fatal(err)
	}
	var dispatched atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		dispatched.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"id\":\"stream\",\"model\":\"model-test\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"delivered response\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2,\"total_tokens\":7}}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(providerID, "model-test")
	cfg.maintenance = noMaintenance{}
	runtime := poMCPOpen(t, cfg)
	installed := runtime.installAndInspect(source, fixtureCommandKey("install-provider"))
	runtime.must(delivery.PluginsSetEnablement, runtime.enablement(installed.ID, true), fixtureCommandKey("enable-provider"))
	runtime.must(delivery.BindingsChoose, runtime.choose(extension.ModelProviderRole(providerID), installed.ID, "model-provider"), fixtureCommandKey("select-provider"))
	runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(runtime, providerID).Version,
		Provider:   providerID,
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, fixtureCommandKey("configure-provider"))
	ctx := t.Context()
	session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Mismatched stream receipt"}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Answer the question."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "inconsistent provider stream to settle")
	settled, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || settled.Run.Status != protocol.RunStatusFinished || settled.Run.Outcome == nil || settled.Run.Outcome.Kind != runoutcome.Failed {
		t.Fatalf("Run accepted an inconsistent receipt: %+v, %v", settled, err)
	}
	if dispatched.Load() != 1 || settled.Steps != 1 {
		t.Fatalf("dispatches = %d, metrics = %+v", dispatched.Load(), settled)
	}
	calls, err := runtime.api.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", protocol.ListInvocationsRequest{SessionKey: started.SessionKey, RunID: started.RunID})
	if err != nil || len(calls.Data) != 1 || calls.Data[0].State != protocol.ModelInvocationFailed || calls.Data[0].ObservedText != "" {
		t.Fatalf("logical Model calls = %+v, %v", calls, err)
	}
	endpoints, err := runtime.api.query[*protocol.Page[protocol.Attempt]](ctx, "invocations.attempts", protocol.ListAttemptsRequest{CallID: calls.Data[0].ID})
	if err != nil || len(endpoints.Data) != 1 {
		t.Fatalf("physical endpoints = %+v, %v", endpoints, err)
	}
	endpoint := endpoints.Data[0]
	if endpoint.State != protocol.AttemptUnknown || endpoint.Response != nil || endpoint.Problem == nil || endpoint.Problem.Code != "dispatch_unknown" {
		t.Fatalf("physical endpoint accepted unconfirmed output: %+v", endpoint)
	}
}

func TestRejectedModelConstructionReleasesItsInstalledHandle(t *testing.T) {
	const providerID = "openai-compatible"
	open, err := modelprovider.OpenChatMethod()
	if err != nil {
		t.Fatal(err)
	}
	source, evidence := probeFirstParty(t, "providers", messageFault{method: open.Method().Name(), mode: "mismatch-chat-original"})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("a rejected model construction reached the upstream API")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(providerID, "model-test")
	cfg.maintenance = noMaintenance{}
	r := poMCPOpen(t, cfg)
	installed := r.installAndInspect(source, fixtureCommandKey("install-provider"))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("enable-provider"))
	r.must(delivery.BindingsChoose, r.choose(extension.ModelProviderRole(providerID), installed.ID, "model-provider"), fixtureCommandKey("select-provider"))
	r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(r, providerID).Version,
		Provider:   providerID,
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, fixtureCommandKey("configure-provider"))
	ctx := t.Context()
	session, err := r.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Rejected provider construction"}})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = r.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Start with the selected provider."}}, nil)
	if !errors.Is(err, protocol.ErrModelUnavailable) {
		t.Fatalf("opening accepted the changed construction identity: %v", err)
	}
	readHandle := func(suffix string) modelprovider.Handle {
		t.Helper()
		data, err := os.ReadFile(evidence + suffix)
		if err != nil {
			t.Fatal(err)
		}
		var handle modelprovider.Handle
		if err := json.Unmarshal(data, &handle); err != nil {
			t.Fatal(err)
		}
		if err := handle.Validate(); err != nil {
			t.Fatal(err)
		}
		return handle
	}
	if opened, closed := readHandle(".opened"), readHandle(".closed"); opened != closed {
		t.Fatalf("provider closed handle %q, want the rejected construction's handle %q", closed.ID, opened.ID)
	}
}

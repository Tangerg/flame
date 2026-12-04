package bootstrap

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/modelprovider"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
)

func activateModelProviders(r *poMCPRuntime) *protocol.PluginInstallation {
	r.t.Helper()
	installed := r.installAndInspect(filepath.Join(firstPartyPackages, "providers"), "provider-install")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "provider-enable")
	installed = r.pluginInstallation(installed.ID)
	for _, contribution := range installed.Selected.Contributions {
		for i, role := range contribution.SelectionRoles {
			r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{Role: role, InstallationID: installed.ID, Contribution: contribution.ID}, fmt.Sprintf("select-model-provider-%s-%d", installed.ID, i))
		}
	}
	return installed
}

func TestInstalledModelProviderAbsenceAndDisablementLeaveManagementAvailable(t *testing.T) {
	cfg := poMCPConfig(t)
	cfg.modelProviders = nil
	r := poMCPOpen(t, cfg)
	failed := r.endpoint.Invoke(t.Context(), delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "needs a provider"}, protocol.CallMetadata{IdempotencyKey: "without-provider", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if failed.Failure == nil || !errors.Is(failed.Failure, protocol.ErrPluginUnavailable) {
		t.Fatalf("absent provider = %v", failed.Failure)
	}
	installed := activateModelProviders(r)
	r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "historical session"}, "with-provider")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-provider")
	failed = r.endpoint.Invoke(t.Context(), delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "disabled provider"}, protocol.CallMetadata{IdempotencyKey: "without-enabled-provider", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if failed.Failure == nil || !errors.Is(failed.Failure, protocol.ErrPluginUnavailable) {
		t.Fatalf("disabled provider = %v", failed.Failure)
	}
	page := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.Session])
	if len(page.Data) != 1 || page.Data[0].Title != "historical session" {
		t.Fatalf("provider withdrawal changed history: %+v", page.Data)
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-provider-again")
	r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "enabled again"}, "with-reenabled-provider")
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
	cfg := poMCPConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection("openai-compatible", "frozen-model")
	cfg.approvalMode = approval.ModeYolo
	cfg.maintenance = noMaintenance{}
	r := poMCPOpen(t, cfg)
	installed := activateModelProviders(r)
	configure := func(endpoint, key, command string) {
		r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Provider: "openai-compatible", BaseURL: &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &endpoint}, APIKey: &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &key}}, command)
	}
	configure(original.URL, "original-key", "configure-original")
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "original provider"}, "create-original").(*protocol.Session)
	options := protocol.CallMetadata{IdempotencyKey: "start-original", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version), ClientCapabilities: &protocol.ClientCapabilities{InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion}}}}
	started := r.endpoint.Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "ask before continuing"}}}, options)
	if started.Failure != nil {
		t.Fatal(started.Failure)
	}
	for _, err := range started.Events {
		if err != nil {
			t.Fatal(err)
		}
	}
	runID := started.Value.(*protocol.StartRunResponse).RunID
	waiting := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: runID}, "").(*protocol.RunRef)
	if waiting.Status != protocol.RunStatusWaiting || calls.Load() != 1 {
		t.Fatalf("run did not retain its original wait: %+v calls=%d", waiting, calls.Load())
	}
	blocked := r.endpoint.Invoke(t.Context(), delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: installed.ID}, protocol.CallMetadata{IdempotencyKey: "remove-captured-provider", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if blocked.Failure == nil || !errors.Is(blocked.Failure, protocol.ErrPluginInUse) {
		t.Fatalf("waiting provider was not retained: %v", blocked.Failure)
	}
	configure(replacement.URL, "replacement-key", "change-current-provider")
	r = reopenPluginRuntime(t, r, &cfg)
	if _, err := r.host.application.delivery.Models.ListProviders(t.Context()); err != nil {
		t.Fatal(err)
	}
	options.IdempotencyKey = ""
	pendingResult := r.endpoint.Invoke(t.Context(), delivery.InterruptsList, protocol.ListInterruptsRequest{RootRunID: runID}, options)
	if pendingResult.Failure != nil {
		t.Fatal(pendingResult.Failure)
	}
	pending := pendingResult.Value.(*protocol.Page[protocol.PendingInterruptSet])
	if len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
		t.Fatalf("restored wait: %+v", pending)
	}
	options.IdempotencyKey = "resume-original"
	resumed := r.endpoint.Invoke(t.Context(), delivery.RunsResume, protocol.ResumeRunRequest{RunID: runID, Responses: []protocol.InterruptResponse{{ItemID: pending.Data[0].Interrupts[0].ItemID, Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseAnswer, Answers: [][]string{{"Yes"}}}}}}, options)
	if resumed.Failure != nil {
		t.Fatal(resumed.Failure)
	}
	for _, err := range resumed.Events {
		if err != nil {
			t.Fatal(err)
		}
	}
	finished := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: runID}, "").(*protocol.RunRef)
	if finished.Status != protocol.RunStatusFinished || finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed || calls.Load() != 2 || replacementCalls.Load() != 0 {
		t.Fatalf("original provider was replaced or repeated: %+v original=%d replacement=%d", finished, calls.Load(), replacementCalls.Load())
	}
}

func TestSelectedModelAdaptersCoexistPerProvider(t *testing.T) {
	cfg := poMCPConfig(t)
	cfg.modelProviders = nil
	r := poMCPOpen(t, cfg)
	first := activateModelProviders(r)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Work with the available provider"}, "provider-session").(*protocol.Session)
	other := r.installAndInspect(filepath.Join(firstPartyPackages, "providers"), "other-install")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: other.ID, Enabled: true}, "other-enable")
	r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{Role: extension.ModelProviderRole("openai"), InstallationID: other.ID, Contribution: "model-provider"}, "other-openai")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: first.ID, Enabled: false}, "withdraw-first")
	result := r.must("providers.list", struct{}{}, "").(*protocol.Page[protocol.Provider])
	if len(result.Data) != 1 || result.Data[0].ID != "openai" {
		t.Fatalf("available providers after withdrawal = %+v", result.Data)
	}
	upstream := httptest.NewServer(http.HandlerFunc(serveCompletedResponses))
	t.Cleanup(upstream.Close)
	r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{
		Provider: "openai",
		APIKey:   &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: new("test-key")},
		BaseURL:  &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &upstream.URL},
	}, "configure-available-provider")
	memory := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	ctx := protocolLifecycleContext(t.Context())
	started, events, err := r.api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID, Provider: "openai", Model: completedResponsesModel,
		Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Finish this run."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "Run with the utility provider withdrawn")
	finished, err := r.api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil || finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
		t.Fatalf("Run using the available provider = %+v, %v", finished, err)
	}
	r.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: memory.ID}, "remove-memory-after-run")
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
	cfg := poMCPConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection("openai", "gpt-5.6-sol")
	cfg.maintenance = noMaintenance{}
	runtime := poMCPOpen(t, cfg)
	activateModelProviders(runtime)
	runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{
		Provider: "openai",
		APIKey:   &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: new("test-key")},
		BaseURL:  &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &upstream.URL},
	}, "configure-provider")

	for _, test := range []struct {
		name      string
		params    *protocol.GenerationParams
		wantSteps int
	}{
		{name: "preparation refused", params: &protocol.GenerationParams{Stop: []string{"end"}}},
		{name: "dispatched without a response", wantSteps: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			wantDispatch := test.wantSteps != 0
			priorExchanges := exchanges.Load()
			session, err := runtime.api.CreateSession(ctx, protocol.CreateSessionRequest{Title: test.name})
			if err != nil {
				t.Fatal(err)
			}
			started, events, err := runtime.api.StartRun(protocolLifecycleContext(ctx), protocol.StartRunRequest{
				SessionID: session.ID,
				Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Answer the question."}},
				Params:    test.params,
			})
			if err != nil {
				t.Fatal(err)
			}
			waitForRunEvents(t, collectRunEvents(events), "model exchange to settle")
			settled, err := runtime.api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
			if err != nil || settled.Status != protocol.RunStatusFinished || settled.Outcome == nil {
				t.Fatalf("Run did not settle: %+v, %v", settled, err)
			}
			if !wantDispatch && settled.Outcome.Type != runoutcome.Failed {
				t.Fatalf("preparation refusal outcome = %+v, want failed", settled.Outcome)
			}
			if settled.Metrics.Steps != test.wantSteps || (len(settled.Outcome.UnresolvedEffects) != 0) != wantDispatch {
				t.Fatalf("Run metrics = %+v, outcome = %+v", settled.Metrics, settled.Outcome)
			}
			calls, err := runtime.api.ListModelInvocations(ctx, protocol.ListModelInvocationsRequest{RunID: started.RunID})
			if err != nil || len(calls.Data) != 1 || calls.Data[0].State != protocol.ModelInvocationFailed {
				t.Fatalf("logical Model calls = %+v, %v, want one failed call", calls, err)
			}
			endpoints, err := runtime.api.ListModelEndpoints(ctx, protocol.ListModelEndpointsRequest{ParentCallID: calls.Data[0].CallID})
			if err != nil || len(endpoints.Data) != test.wantSteps {
				t.Fatalf("physical endpoints = %+v, %v, want %d", endpoints, err, test.wantSteps)
			}
			if wantDispatch && endpoints.Data[0].State != protocol.ModelInvocationUnknown {
				t.Fatalf("unconfirmed physical endpoint = %+v", endpoints.Data[0])
			}
			if dispatched := exchanges.Load() > priorExchanges; dispatched != wantDispatch {
				t.Fatalf("upstream received a generation request = %t, want %t", dispatched, wantDispatch)
			}
		})
	}
}

func modelProviderProbe(t *testing.T, evidence, method, mode string) string {
	t.Helper()
	source := filepath.Join(t.TempDir(), "providers")
	if err := os.CopyFS(source, os.DirFS(filepath.Join(firstPartyPackages, "providers"))); err != nil {
		t.Fatal(err)
	}
	const probe = "./bin/response-probe"
	build := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-o", filepath.Join(source, probe), "./testdata/managed-message-loss")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build provider response probe: %v: %s", err, output)
	}
	manifest, err := json.Marshal(map[string]any{
		"$schema": "https://agent-plugins.org/schemas/1.0.0/mcp.schema.json",
		"mcpServers": map[string]any{"providers": map[string]any{
			"type": "stdio", "command": probe, "args": []string{evidence, "./bin/providers", method, "", mode},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "mcp.json"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, source)
	return source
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
	replacement, err := pluginmcp.EncodeReply(receipt, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	replyFile := filepath.Join(t.TempDir(), "replacement.json")
	if err := os.WriteFile(replyFile, replacement.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	source := modelProviderProbe(t, replyFile, stream.Descriptor().Name, "replace-response")
	var dispatched atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		dispatched.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"id\":\"stream\",\"model\":\"model-test\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"delivered response\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2,\"total_tokens\":7}}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(upstream.Close)
	cfg := poMCPConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(providerID, "model-test")
	cfg.maintenance = noMaintenance{}
	runtime := poMCPOpen(t, cfg)
	installed := runtime.installAndInspect(source, "install-provider")
	runtime.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-provider")
	runtime.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{
		Role: extension.ModelProviderRole(providerID), InstallationID: installed.ID, Contribution: "model-provider",
	}, "select-provider")
	runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{
		Provider: providerID,
		APIKey:   &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: new("test-key")},
		BaseURL:  &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &upstream.URL},
	}, "configure-provider")
	ctx := protocolLifecycleContext(t.Context())
	session, err := runtime.api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "Mismatched stream receipt"})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := runtime.api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Answer the question."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "inconsistent provider stream to settle")
	settled, err := runtime.api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil || settled.Status != protocol.RunStatusFinished || settled.Outcome == nil || settled.Outcome.Type != runoutcome.Failed {
		t.Fatalf("Run accepted an inconsistent receipt: %+v, %v", settled, err)
	}
	if dispatched.Load() != 1 || settled.Metrics.Steps != 1 || len(settled.Outcome.UnresolvedEffects) != 1 {
		t.Fatalf("dispatches = %d, metrics = %+v, outcome = %+v", dispatched.Load(), settled.Metrics, settled.Outcome)
	}
	calls, err := runtime.api.ListModelInvocations(ctx, protocol.ListModelInvocationsRequest{RunID: started.RunID})
	if err != nil || len(calls.Data) != 1 || calls.Data[0].State != protocol.ModelInvocationFailed || calls.Data[0].KnownResponse != "" {
		t.Fatalf("logical Model calls = %+v, %v", calls, err)
	}
	endpoints, err := runtime.api.ListModelEndpoints(ctx, protocol.ListModelEndpointsRequest{ParentCallID: calls.Data[0].CallID})
	if err != nil || len(endpoints.Data) != 1 {
		t.Fatalf("physical endpoints = %+v, %v", endpoints, err)
	}
	endpoint := endpoints.Data[0]
	if endpoint.State != protocol.ModelInvocationUnknown || endpoint.Response != "" || !strings.Contains(endpoint.Failure, "stream receipt disagrees with delivered response") {
		t.Fatalf("physical endpoint accepted unconfirmed output: %+v", endpoint)
	}
}

func TestRejectedModelConstructionReleasesItsInstalledHandle(t *testing.T) {
	const providerID = "openai-compatible"
	open, err := modelprovider.OpenChatMethod()
	if err != nil {
		t.Fatal(err)
	}
	evidence := filepath.Join(t.TempDir(), "model-handle")
	source := modelProviderProbe(t, evidence, open.Name(), "mismatch-chat-original")
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("a rejected model construction reached the upstream API")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(upstream.Close)
	cfg := poMCPConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(providerID, "model-test")
	cfg.maintenance = noMaintenance{}
	r := poMCPOpen(t, cfg)
	installed := r.installAndInspect(source, "install-provider")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-provider")
	r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{
		Role: extension.ModelProviderRole(providerID), InstallationID: installed.ID, Contribution: "model-provider",
	}, "select-provider")
	r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{
		Provider: providerID,
		APIKey:   &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: new("test-key")},
		BaseURL:  &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &upstream.URL},
	}, "configure-provider")
	ctx := protocolLifecycleContext(t.Context())
	session, err := r.api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "Rejected provider construction"})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = r.api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Start with the selected provider."}},
	})
	if err == nil || !strings.Contains(err.Error(), "original construction identity changed") {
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

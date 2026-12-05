package bootstrap

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/modelprovider"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
)

func TestParkedCancellationRecoversTheOriginalProviderRelease(t *testing.T) {
	const providerID = "openai-compatible"
	const modelID = "retirement-test"
	closeMethod, err := modelprovider.CloseMethod()
	if err != nil {
		t.Fatal(err)
	}
	evidence := filepath.Join(t.TempDir(), "provider-release")
	source := modelProviderProbe(t, evidence, closeMethod.Name(), "lose-provider-release")
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		const question = `{"id":"before-cancel","model":"retirement-test","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"pause-for-retirement","type":"function","function":{"name":"ask_user","arguments":"{\"questions\":[{\"question\":\"Continue?\"}]}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", question)
	}))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(providerID, modelID)
	cfg.approvalMode = approval.ModeYolo
	cfg.maintenance = noMaintenance{}
	runtime := poMCPOpen(t, cfg)
	installed := runtime.installAndInspect(source, "install-retirement-provider")
	runtime.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-retirement-provider")
	runtime.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{
		Role: extension.ModelProviderRole(providerID), InstallationID: installed.ID, Contribution: "model-provider",
	}, "select-retirement-provider")
	runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{
		Provider: providerID,
		APIKey:   &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: new("test-key")},
		BaseURL:  &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &upstream.URL},
	}, "configure-retirement-provider")
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Cancel a parked provider Run"}, "retirement-session").(*protocol.Session)
	options := protocol.CallMetadata{IdempotencyKey: "start-retirement", RequestMeta: protocol.RequestMeta{
		ProtocolVersion:    new(protocol.Version),
		ClientCapabilities: &protocol.ClientCapabilities{InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion}},
	}}
	ctx := t.Context()
	opening := runtime.Endpoint().Invoke(ctx, delivery.RunsStart, protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Ask before continuing."}},
	}, options)
	started, events, err := opening.Stream[*protocol.StartRunResponse, protocol.RunEvent](delivery.RunsStart.String())
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "the Run to park with its selected provider")
	get := protocol.GetRunRequest{RunID: started.RunID}
	if waiting := runtime.must(delivery.RunsGet, get, "").(*protocol.RunRef); waiting.Status != protocol.RunStatusWaiting {
		t.Fatalf("Run did not park: %+v", waiting)
	}
	request := protocol.CancelRunRequest{RunID: started.RunID, Reason: "Stop the parked Run."}
	options.IdempotencyKey = "cancel-retirement"
	first := runtime.Endpoint().Invoke(ctx, delivery.RunsCancel, request, options)
	if !errors.Is(first.Failure, protocol.ErrInternalError) {
		t.Fatalf("lost provider release acknowledgement = %v, want unconfirmed cancellation", first.Failure)
	}
	committed := runtime.must(delivery.RunsGet, get, "").(*protocol.RunRef)
	if committed.Outcome == nil || committed.Outcome.Type != runoutcome.Canceled {
		t.Fatalf("lost release acknowledgement erased the committed outcome: %+v", committed)
	}
	readCommand := func(suffix string) string {
		t.Helper()
		command, err := os.ReadFile(evidence + suffix)
		if err != nil {
			t.Fatal(err)
		}
		return string(command)
	}
	original := readCommand(".close")
	if readCommand(".receipt") != original {
		t.Fatal("initial receipt lookup addressed another provider command")
	}
	settled, err := runtime.Endpoint().Call[protocol.CancelRunRequest, *protocol.CancelRunResponse](ctx, delivery.RunsCancel, request, options)
	if err != nil || settled.Run.ID != request.RunID || settled.Run.Outcome == nil ||
		settled.Run.Outcome.Type != runoutcome.Canceled || settled.Run.Outcome.Detail != request.Reason {
		t.Fatalf("original cancellation retry = %+v, %v", settled, err)
	}
	if recovered := readCommand(".recovered"); recovered != original || calls.Load() != 1 {
		t.Fatalf("cancellation recovered provider command %q, want %q, model calls = %d", recovered, original, calls.Load())
	}
}

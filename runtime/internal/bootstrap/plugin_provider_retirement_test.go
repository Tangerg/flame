package bootstrap

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestParkedCancellationRecoversTheOriginalProviderRelease(t *testing.T) {
	const providerID = "openai-compatible"
	const modelID = "retirement-test"
	closeMethod, err := modelprovider.CloseMethod()
	if err != nil {
		t.Fatal(err)
	}
	source, evidence := probeFirstParty(t, "providers", messageFault{method: closeMethod.Method().Name(), mode: "lose-provider-release"})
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
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Cancel a parked provider Run"}, "retirement-session").(*protocol.SessionInfo)
	options := protocol.CallMetadata{IdempotencyKey: "start-retirement", RequestMeta: protocol.RequestMeta{
		ClientCapabilities: &protocol.ClientCapabilities{InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion}},
	}}
	ctx := t.Context()
	events := observeBefore(t, delivery.WithRequestMeta(ctx, options.RequestMeta), runtime.api, session.ID)
	opening := runtime.Endpoint().Invoke(ctx, delivery.RunsStart, protocol.StartRunRequest{
		Target: existingTarget(session), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Ask before continuing."}},
	}, options)
	started, err := opening.Response[*protocol.Started](delivery.RunsStart.String())
	if err == nil {
		events.rootID = started.RunID
	}
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "the Run to park with its selected provider")
	get := protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID}
	if waiting := runtime.must(delivery.RunsGet, get, "").(*protocol.RunDetail).Run; waiting.Status != protocol.RunStatusWaiting {
		t.Fatalf("Run did not park: %+v", waiting)
	}
	request := cancelRequest(t, runtime.api, started.RunID, "Stop the parked Run.")
	options.IdempotencyKey = "cancel-retirement"
	first := runtime.Endpoint().Invoke(ctx, delivery.RunsCancel, request, options)
	if !errors.Is(first.Failure, protocol.ErrInternalError) {
		t.Fatalf("lost provider release acknowledgement = %v, want unconfirmed cancellation", first.Failure)
	}
	committed := runtime.must(delivery.RunsGet, get, "").(*protocol.RunDetail).Run
	if committed.Outcome == nil || committed.Outcome.Kind != runoutcome.Canceled {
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
	settled, err := runtime.Endpoint().Call[protocol.CancelRunRequest, *protocol.Cancellation](ctx, delivery.RunsCancel, request, options)
	if err != nil || settled.RunID != request.RunID || settled.Outcome == nil ||
		settled.Outcome.Kind != runoutcome.Canceled || settled.Outcome.Detail != request.Reason {
		t.Fatalf("original cancellation retry = %+v, %v", settled, err)
	}
	if recovered := readCommand(".recovered"); recovered != original || calls.Load() != 1 {
		t.Fatalf("cancellation recovered provider command %q, want %q, model calls = %d", recovered, original, calls.Load())
	}
}

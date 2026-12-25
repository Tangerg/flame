package bootstrap

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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

// A provider that dies after it released a client has still released it.
func TestRunEndsWhenItsProviderDiesAfterReleasingIt(t *testing.T) {
	const providerID = "openai-compatible"
	const modelID = "retirement-test"
	closeMethod, err := modelprovider.CloseMethod()
	if err != nil {
		t.Fatal(err)
	}
	source, evidence := probeFirstParty(t, "providers", messageFault{method: closeMethod.Method().Name(), mode: "response"})
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reply := `{"id":"reply","model":"retirement-test","choices":[{"index":0,"delta":{"role":"assistant","content":"done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`
		if calls.Add(1) == 1 {
			reply = `{"id":"before-cancel","model":"retirement-test","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"pause-for-retirement","type":"function","function":{"name":"ask_user","arguments":"{\"questions\":[{\"question\":\"Continue?\"}]}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", reply)
	}))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(providerID, modelID)
	cfg.approvalMode = approval.ModeYolo
	cfg.maintenance = noMaintenance{}
	runtime := poMCPOpen(t, cfg)
	installed := runtime.installAndInspect(source, "install-retirement-provider")
	runtime.must(delivery.PluginsSetEnablement, runtime.enablement(installed.ID, true), "enable-retirement-provider")
	runtime.must(delivery.BindingsChoose, runtime.choose(extension.ModelProviderRole(providerID), installed.ID, "model-provider"), "select-retirement-provider")
	runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(runtime, providerID).Version,
		Provider:   providerID,
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, "configure-retirement-provider")
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Cancel a parked provider Run"}}, fixtureCommandKey("retirement-session")).(*protocol.SessionInfo)

	parked := runtime.runText(session.ID, "Ask before continuing.", fixtureCommandKey("start-retirement"))
	runtime.pendingRequest(parked, protocol.RequestQuestion)
	stop := cancelRequest(t, runtime.api, parked, "Stop the parked Run.")
	canceled, err := stopRun(t.Context(), runtime.Instance, stop, stopKey(fixtureCommandKey("cancel-retirement")))
	requireStopEnded(t, canceled, err, parked, runoutcome.Canceled, stop.Reason)
	withheldResult[struct{}](t, evidence)

	next := runtime.runText(session.ID, "Go on.", fixtureCommandKey("continue-after-retirement"))
	run := runtime.must(delivery.RunsGet, protocol.GetRunRequest{SessionKey: session.Key(), RunID: next}, "").(*protocol.RunDetail).Run
	if run.Outcome == nil || run.Outcome.Kind != runoutcome.Completed || calls.Load() != 2 {
		t.Fatalf("the next Run of the session = %+v after %d model calls", run.Outcome, calls.Load())
	}
}

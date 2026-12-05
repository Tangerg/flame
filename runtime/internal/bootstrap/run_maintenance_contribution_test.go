package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/runmaintenance"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func TestCompletedRunDispatchesToAnInstalledMaintainer(t *testing.T) {
	type event struct {
		ID  string                      `json:"id"`
		Run runmaintenance.CompletedRun `json:"run"`
	}
	var recorded []event
	var mu sync.Mutex
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var observed event
		if err := json.UnmarshalRead(r.Body, &observed); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		recorded = append(recorded, observed)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(sink.Close)
	cfg := testRuntimeConfig(t)
	runtime := poMCPOpen(t, cfg)
	contract, err := runmaintenance.Contract()
	if err != nil {
		t.Fatal(err)
	}
	installed := installCallContributor(t, runtime, buildCallContributor(t), "completed-run", sink.URL, contract)
	if !installed.Selected.Contributions[0].AfterRun {
		t.Fatal("completed Run contribution was not admitted")
	}
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Installed Run maintenance"}, "maintenance-session").(*protocol.Session)
	run := func(ctx context.Context) string {
		t.Helper()
		started, events, err := runtime.api.StartRun(ctx, protocol.StartRunRequest{
			SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Finish the session."}},
		})
		if err != nil {
			t.Fatal(err)
		}
		waitForRunEvents(t, collectRunEvents(events), "installed maintenance")
		finished, err := runtime.api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
		if err != nil || finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
			t.Fatalf("Run did not complete: %+v, %v", finished, err)
		}
		return started.RunID
	}
	ctx := protocolLifecycleContext(t.Context())
	root := run(ctx)
	mu.Lock()
	initial := append([]event(nil), recorded...)
	mu.Unlock()
	if len(initial) != 1 || initial[0].Run != (runmaintenance.CompletedRun{RunID: root, SessionID: session.ID}) {
		t.Fatalf("observed Run completions = %+v", initial)
	}
	binding, found, err := cfg.stores.PluginCommands.Get(ctx, initial[0].ID)
	if err != nil || !found {
		t.Fatalf("original completed Run command was not retained: %v", err)
	}
	method, err := runmaintenance.CompleteMethod()
	if err != nil {
		t.Fatal(err)
	}
	if original := binding.Snapshot(); original.Method != method.Name() || original.Provider.InstallationID.String() != installed.ID || !original.Phase.WasDispatched() {
		t.Fatalf("original completed Run command = %+v", original)
	}
	fake := runtime.Endpoint().Invoke(ctx, delivery.PluginsCall, protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: installed.ID, Digest: installed.Selected.Digest, Contribution: "contributor",
			Contract: contract.Identity().String(), Method: method.Name(),
			Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
		},
		Input: `{"runId":"forged","sessionId":"forged","toolCalls":1,"compacted":false}`,
	}, protocol.CallMetadata{IdempotencyKey: "forged-completion"})
	if fake.Failure == nil {
		t.Fatal("public command accepted a forged Run completion")
	}
	runtime.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-maintenance")
	runtime = reopenPluginRuntime(t, runtime, &cfg)
	run(ctx)
	mu.Lock()
	defer mu.Unlock()
	if len(recorded) != 1 {
		t.Fatalf("Run completions after withdrawal and restart = %+v", recorded)
	}
}

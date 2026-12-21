package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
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
	installed := installCallContributor(t, runtime, fixturePath("call-contributor"), "completed-run", sink.URL, contract)
	if !installed.Details.Contributions[0].AfterRun {
		t.Fatal("completed Run contribution was not admitted")
	}
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Installed Run maintenance"}}, fixtureCommandKey("maintenance-session")).(*protocol.SessionInfo)
	run := func(ctx context.Context) string {
		t.Helper()
		started, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Finish the session."}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitBoundary(t, events, "installed maintenance")
		finished, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, runtime.api, started.RunID))
		if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("Run did not complete: %+v, %v", finished, err)
		}
		return started.RunID
	}
	ctx := t.Context()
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
	if original := binding.Snapshot(); original.Method != method.Method().Name() || original.Provider.InstallationID.String() != installed.ID || !original.Phase.WasDispatched() {
		t.Fatalf("original completed Run command = %+v", original)
	}
	forged := installationCall(installed, "contributor", method.Method().Name(),
		`{"runId":"forged","sessionId":"forged","toolCalls":1,"compacted":false}`)
	fake := runtime.Endpoint().Invoke(ctx, delivery.PluginsCall, forged, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("forged-completion")})
	if fake.Failure == nil {
		t.Fatal("public command accepted a forged Run completion")
	}
	runtime.must(delivery.PluginsSetEnablement, runtime.enablement(installed.ID, false), fixtureCommandKey("disable-maintenance"))
	runtime = reopenPluginRuntime(t, runtime, &cfg)
	run(ctx)
	mu.Lock()
	defer mu.Unlock()
	if len(recorded) != 1 {
		t.Fatalf("Run completions after withdrawal and restart = %+v", recorded)
	}
}

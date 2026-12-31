package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

// serveMaintenanceTrace receives what the installed test plugin was told. Each
// of its commands lasts until finish returns.
func serveMaintenanceTrace(t *testing.T, finish func()) (string, func() runmaintenance.CompletedRun) {
	t.Helper()
	notices := make(chan runmaintenance.CompletedRun)
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		var completed runmaintenance.CompletedRun
		if err := json.UnmarshalRead(request.Body, &completed); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		select {
		case notices <- completed:
		case <-request.Context().Done():
			return
		}
		finish()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(sink.Close)
	return sink.URL, func() runmaintenance.CompletedRun {
		t.Helper()
		select {
		case completed := <-notices:
			return completed
		case <-time.After(lifecycleWaitBudget(t)):
			t.Fatal("no maintainer was told about a completed Run")
			return runmaintenance.CompletedRun{}
		}
	}
}

func TestSessionContinuesWhileAnInstalledPluginMaintainsItsRuns(t *testing.T) {
	working := make(chan struct{})
	finish := sync.OnceFunc(func() { close(working) })
	trace, told := serveMaintenanceTrace(t, func() { <-working })
	defer finish()
	gate, release := context.WithCancel(t.Context())
	defer release()
	model := &materialWindowModel{reply: newReplyStub("done"), holding: make(chan struct{}), release: gate.Done()}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = scriptedProviders{model: model}
	runtime := poMCPOpen(t, cfg)
	runtime.startWorkers()
	contract, err := runmaintenance.Contract()
	if err != nil {
		t.Fatal(err)
	}
	installed := installCallContributor(t, runtime, fixturePath("call-contributor"), "completed-run", trace, contract)
	session := func(key string) string {
		t.Helper()
		return runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: key}}, fixtureCommandKey(key)).(*protocol.SessionInfo).ID
	}
	main, other := session("maintenance-session"), session("other-session")
	completed := func(sessionID, id string) runmaintenance.CompletedRun {
		t.Helper()
		finished := runtime.must(delivery.RunsGet, getRunRequest(t, runtime.api, id), "").(*protocol.RunDetail).Run
		if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("Run did not complete: %+v", finished)
		}
		return runmaintenance.CompletedRun{RunID: id, SessionID: sessionID, FinishedAt: finished.FinishedAt}
	}
	requireTold := func(completed runmaintenance.CompletedRun, observed runmaintenance.CompletedRun) {
		t.Helper()
		if got, want := generatedJSON(t, observed), generatedJSON(t, completed); got != want {
			t.Fatalf("completed Run reached its maintainer as %s, want %s", got, want)
		}
	}

	run := func(key string) runmaintenance.CompletedRun {
		t.Helper()
		return completed(main, runtime.runText(main, "Finish the session.", fixtureCommandKey(key)))
	}
	first := run("first")
	requireTold(first, told())

	// While the first notice is blocked, let two Runs finish in reverse
	// admission order, with the clock moving backwards between completions.
	model.holdNext.Store(true)
	slow := runtime.startText(other, "Finish last.", fixtureCommandKey("slow"))
	waitForSignal(t, model.holding, "concurrent Run")
	second := run("second")
	second.FinishedAt = second.FinishedAt.Add(24 * time.Hour)
	execRuntimeSQL(t, cfg.stores.DataDirectory, fmt.Sprintf(`UPDATE runs SET updated_at = %d WHERE run_id = '%s'`, second.FinishedAt.UnixNano(), second.RunID))
	release()
	awaitBoundary(t, slow, "slow")
	third := completed(other, slow.rootID)
	finish()
	requireTold(second, told())
	requireTold(third, told())
	runtime = reopenPluginRuntime(t, runtime, &cfg)
	runtime.startWorkers()
	fourth := run("fourth")
	requireTold(fourth, told())

	method, err := runmaintenance.CompleteMethod()
	if err != nil {
		t.Fatal(err)
	}
	forged := installationCall(installed, "contributor", method.Method().Name(), generatedJSON(t, first).String())
	if result := runtime.invoke(delivery.PluginsCall, forged, fixtureCommandKey("forged-completion")); result.Failure == nil {
		t.Fatal("public command accepted a forged Run completion")
	}
}

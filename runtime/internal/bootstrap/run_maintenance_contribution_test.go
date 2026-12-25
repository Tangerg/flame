package bootstrap

import (
	json "encoding/json/v2"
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
	t.Cleanup(finish)
	cfg := testRuntimeConfig(t)
	runtime := poMCPOpen(t, cfg)
	runtime.startWorkers()
	contract, err := runmaintenance.Contract()
	if err != nil {
		t.Fatal(err)
	}
	installed := installCallContributor(t, runtime, fixturePath("call-contributor"), "completed-run", trace, contract)
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Installed Run maintenance"}}, fixtureCommandKey("maintenance-session")).(*protocol.SessionInfo)
	run := func(key string) runmaintenance.CompletedRun {
		t.Helper()
		id := runtime.runText(session.ID, "Finish the session.", fixtureCommandKey(key))
		finished := runtime.must(delivery.RunsGet, getRunRequest(t, runtime.api, id), "").(*protocol.RunDetail).Run
		if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("Run did not complete: %+v", finished)
		}
		return runmaintenance.CompletedRun{RunID: id, SessionID: session.ID, FinishedAt: finished.FinishedAt}
	}
	requireTold := func(completed runmaintenance.CompletedRun, observed runmaintenance.CompletedRun) {
		t.Helper()
		if got, want := generatedJSON(t, observed), generatedJSON(t, completed); got != want {
			t.Fatalf("completed Run reached its maintainer as %s, want %s", got, want)
		}
	}

	first := run("first")
	requireTold(first, told())
	second := run("second")
	finish()
	requireTold(second, told())
	runtime = reopenPluginRuntime(t, runtime, &cfg)
	runtime.startWorkers()
	third := run("third")
	requireTold(third, told())

	method, err := runmaintenance.CompleteMethod()
	if err != nil {
		t.Fatal(err)
	}
	forged := installationCall(installed, "contributor", method.Method().Name(), generatedJSON(t, first).String())
	if result := runtime.invoke(delivery.PluginsCall, forged, fixtureCommandKey("forged-completion")); result.Failure == nil {
		t.Fatal("public command accepted a forged Run completion")
	}
}

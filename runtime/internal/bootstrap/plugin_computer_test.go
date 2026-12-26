package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

type computerControl struct {
	ID            string `json:"id"`
	WorkerID      string `json:"workerId"`
	SurfaceDigest string `json:"surfaceDigest"`
	State         string `json:"state"`
	Reason        string `json:"reason"`
	Operation     struct {
		ID string `json:"id"`
	} `json:"operation"`
}

type computerFixture struct {
	*callingRuntime
	installation string
	request      func(method string, input any) protocol.CallPluginRequest
}

func openComputer(t *testing.T) computerFixture {
	t.Helper()
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	f := connectCallingModel(t, cfg)
	installed := f.installAndInspect(packageWithBackendFixture(t, "computer", "computer-engine.ts"), fixtureCommandKey("install-computer"))
	engine, err := filepath.Abs("../../../plugins/computer/backend/fixtures/engine.mjs")
	if err != nil {
		t.Fatal(err)
	}
	f.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{
		ReleaseID: protocol.ReleaseID{InstallationID: installed.ID, Release: installed.Selected.Digest}, Version: installed.Version,
		Inputs: map[string]protocol.SecretEdit{"cua-application": {Op: protocol.SecretSet, Value: &engine}},
	}, fixtureCommandKey("configure-computer"))
	f.switchPlugin(installed, true, "enable-computer")
	f.awaitTool(installed.ID, "computer_js")
	f.openSession()
	return computerFixture{f, installed.ID, installedCapabilityRequests(t, f.pluginInstallation(installed.ID), "computer-control")}
}

func (f computerFixture) call(method string, input any, key string, output any) {
	f.t.Helper()
	if err := json.Unmarshal([]byte(f.mustPluginCall(f.request("flame.computer/"+method, input), key)), output); err != nil {
		f.t.Fatalf("%s: %v", method, err)
	}
}

func (f computerFixture) allowControl(key string) computerControl {
	f.t.Helper()
	var control computerControl
	f.call("open.v2", map[string]int{"leaseSeconds": 900}, fixtureCommandKey(key), &control)
	if control.State != "ready" {
		f.t.Fatalf("the control did not start: %+v", control)
	}
	return control
}

// agentRuns lets the model run code on the computer in one Run.
func (f computerFixture) agentRuns(control computerControl, code string) callingRun {
	f.t.Helper()
	f.made.Store(0)
	f.calls = []chat.ToolCall{{Name: "computer_js", Arguments: generatedJSON(f.t, map[string]any{
		"session_id": control.ID, "worker_id": control.WorkerID, "surface_digest": control.SurfaceDigest,
		"arguments": map[string]string{"code": code},
	}).String()}}
	return f.start()
}

func (r callingRun) requireCall(state protocol.ItemState, result string) {
	r.t.Helper()
	r.end()
	if call := r.lastCall(); call.State != state || len(call.Body.Result) != 1 || !strings.Contains(call.Body.Result[0].Text, result) {
		r.t.Fatalf("the call should be %s with %q: %s", state, result, generatedJSON(r.t, call))
	}
}

// operations reads the whole log, newest first, in pages of two. An operation
// without an end has a question mark.
func (f computerFixture) operations() (ids, methods []string) {
	f.t.Helper()
	query := map[string]any{"limit": 2}
	for {
		var page struct {
			Entries []struct {
				ID      string `json:"id"`
				Method  string `json:"method"`
				Settled bool   `json:"settled"`
			} `json:"entries"`
			Next string `json:"next"`
		}
		f.call("history.v1", query, "", &page)
		for _, entry := range page.Entries {
			method := strings.TrimPrefix(entry.Method, "flame.computer/")
			if !entry.Settled {
				method += "?"
			}
			ids, methods = append(ids, entry.ID), append(methods, method)
		}
		if page.Next == "" {
			return ids, methods
		}
		query["before"] = page.Next
	}
}

// awaitControl returns the control once begin has brought it into a state.
func (f computerFixture) awaitControl(state string, begin func()) computerControl {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(f.t.Context(), lifecycleWaitBudget(f.t))
	defer cancel()
	watched := f.Endpoint().Invoke(ctx, delivery.PluginsStream, f.request("flame.computer/watch.v2", struct{}{}), protocol.CommandOptions{})
	if watched.Failure != nil {
		f.t.Fatal(watched.Failure)
	}
	begin()
	var last computerControl
	for raw, err := range watched.Events {
		if err != nil {
			f.t.Fatalf("the control should be %s: %+v: %v", state, last, err)
		}
		event := raw.(protocol.PluginStreamEvent)
		if event.Chunk == nil {
			continue
		}
		var snapshot struct {
			Session computerControl `json:"session"`
		}
		if err := json.Unmarshal(event.Chunk.Data, &snapshot); err != nil {
			f.t.Fatal(err)
		}
		if last = snapshot.Session; last.State == state {
			return last
		}
	}
	f.t.Fatalf("the control should be %s: %+v", state, last)
	return last
}

// The log says what was done on the computer, whoever asked for it and however
// it ended.
func TestComputerLogHoldsEveryOperationThatReachedTheComputer(t *testing.T) {
	f := openComputer(t)
	requireOperations := func(want ...string) []string {
		t.Helper()
		ids, methods := f.operations()
		if !slices.Equal(methods, want) {
			t.Fatalf("the log holds %q, want %q", methods, want)
		}
		return ids
	}

	f.agentRuns(computerControl{ID: "none", WorkerID: "none", SurfaceDigest: strings.Repeat("0", 64)}, "read the title").
		requireCall(protocol.ItemFailed, "session_required")
	requireOperations()

	control := f.allowControl("open")
	f.agentRuns(control, "read the title").requireCall(protocol.ItemSettled, "read the title")
	completed := requireOperations("computer_js", "open.v2")[0]

	var held callingRun
	hold := func() { held = f.agentRuns(control, "hold") }
	busy := f.awaitControl("executing", hold)
	var ended computerControl
	f.call("stop.v2", map[string]string{"sessionId": busy.ID, "operationId": busy.Operation.ID}, fixtureCommandKey("end-control"), &ended)
	if ended.State != "closed" || ended.Reason != "user" {
		t.Fatalf("the person did not end the control: %+v", ended)
	}
	held.requireCall(protocol.ItemFailed, "ended without a result")

	control = f.allowControl("open-again")
	f.awaitControl("executing", hold)
	if ended := f.awaitControl("closed", func() { held.stop() }); ended.Reason != "canceled" {
		t.Fatalf("the Run was stopped, but the control says %+v", ended)
	}
	held.end()
	requireOperations("computer_js", "open.v2", "stop.v2", "computer_js", "computer_js", "open.v2")

	control = f.allowControl("open-once-more")
	lost := f.request("flame.computer/execute.v1", map[string]string{
		"sessionId": control.ID, "workerId": control.WorkerID, "surfaceDigest": control.SurfaceDigest,
		"tool": "js", "argumentsJSON": `{"code":"exit-backend"}`,
	})
	if result := f.invoke(delivery.PluginsCall, lost, fixtureCommandKey("lost")); !errors.Is(result.Failure, protocol.ErrOutcomeUnknown) {
		t.Fatalf("the backend ended during the operation, but its command says %v", result.Failure)
	}
	f.awaitBackend(f.installation, protocol.BackendRunning)
	want := []string{"execute.v1?", "open.v2", "computer_js", "open.v2", "stop.v2", "computer_js", "computer_js", "open.v2"}
	before := requireOperations(want...)

	f.poMCPRuntime = reopenPluginRuntime(t, f.poMCPRuntime, &f.cfg)
	f.awaitBackend(f.installation, protocol.BackendRunning)
	if after := requireOperations(want...); !slices.Equal(after, before) {
		t.Fatalf("a restart changed the log: %q, before %q", after, before)
	}
	var record struct {
		InputJSON   string `json:"inputJSON"`
		OutcomeJSON string `json:"outcomeJSON"`
	}
	f.call("result.v1", map[string]string{"id": completed}, "", &record)
	if !strings.Contains(record.InputJSON, `"code":"read the title"`) || !strings.Contains(record.OutcomeJSON, `"text":"read the title"`) {
		t.Fatalf("the log lost what the agent did: %+v", record)
	}
}

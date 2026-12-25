package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/invocation"
)

const acceptedCrashMCPEnv = "FLAME_TEST_ACCEPTED_MCP_URL"
const acceptedCrashMCPRunnerEnv = "FLAME_TEST_ACCEPTED_MCP_RUNNER"
const acceptedCrashMCPTool = "accepted_continuation_probe"
const acceptedRecoveryProbeEnv = "FLAME_TEST_ACCEPTED_RECOVERY_PROBE"
const unrelatedRecoveryProbePrompt = "Wait for the interrupted model call."

type heldMCPReconnect struct {
	url        string
	cold       atomic.Bool
	refusing   atomic.Bool
	connecting chan struct{}
	release    func()
}

func newHeldMCPReconnect(t *testing.T, restoredTool string) *heldMCPReconnect {
	t.Helper()
	releaseConnection := make(chan struct{})
	fixture := &heldMCPReconnect{
		connecting: make(chan struct{}),
		release:    sync.OnceFunc(func() { close(releaseConnection) }),
	}
	connecting := sync.OnceFunc(func() { close(fixture.connecting) })
	original := poMCPRemoteHandler(t, acceptedCrashMCPTool)
	restored := poMCPRemoteHandler(t, restoredTool)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if !fixture.cold.Load() {
			original.ServeHTTP(w, request)
			return
		}
		connecting()
		select {
		case <-releaseConnection:
			if fixture.refusing.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			restored.ServeHTTP(w, request)
		case <-request.Context().Done():
		}
	}))
	fixture.url = server.URL
	t.Cleanup(server.Close)
	t.Cleanup(fixture.release)
	return fixture
}

func (r *poMCPRuntime) registerContinuationMCP(url string) string {
	r.t.Helper()
	installExternalConnector(r)
	server := r.createUserServer(protocol.MCPServerDraft{
		Name:        "accepted-continuation-source",
		Enabled:     true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: url},
		HandshakeMS: 5000,
	}, "register-continuation-source")
	r.poMCPTools(&server, continuationMCPToolReady)
	return server
}

func continuationMCPToolReady(tools []protocol.MCPTool) bool {
	return len(tools) == 1 && tools[0].Name == acceptedCrashMCPTool
}

func TestAcceptedContinuationKeepsOwnershipWhileMCPReconnects(t *testing.T) {
	t.Run("original_catalog", func(t *testing.T) {
		testAcceptedContinuationMCPStartup(t, acceptedCrashMCPTool, runoutcome.Completed)
	})
	t.Run("changed_catalog", func(t *testing.T) {
		testAcceptedContinuationMCPStartup(t, "replacement_continuation_probe", runoutcome.Lost)
	})
	t.Run("controls_after_reattachment", func(t *testing.T) {
		testAcceptedContinuationMCPStartup(t, acceptedCrashMCPTool, runoutcome.Canceled)
	})
}

func TestRecoveringRunStopsBeforeItsApprovedAction(t *testing.T) {
	f := startRecoveringMCPRun(t, acceptedCrashMCPTool)
	ctx := acceptedCrashContext(t)
	recovering, err := f.host.Endpoint().Call[protocol.GetRunRequest, *protocol.RunDetail](ctx, delivery.RunsGet, f.lookup(t, f.id), protocol.CommandOptions{})
	if err != nil || !recovering.Run.Recovering || !recovering.Run.Actions.Cancel.Allowed {
		t.Fatalf("the recovering Run cannot be stopped: %+v, %v", recovering, err)
	}
	const key, reason = "stop-of-the-recovering-run", "Stop before the original tools are back."
	request := protocol.CancelRunRequest{SessionKey: recovering.Run.Key(), RunID: f.id, Condition: recovering.Run.Actions.Cancel.Condition.Token, Reason: reason}
	reply, err := stopRun(ctx, f.host, request, acceptedStop(key))
	requireStopRequested(t, reply, err, f.id)
	f.upstream.release()
	reply, err = stopRun(ctx, f.host, request, stopKey(key))
	requireStopEnded(t, reply, err, f.id, runoutcome.Canceled, reason)
	if effect, err := os.ReadFile(filepath.Join(f.home, "effect.txt")); !os.IsNotExist(err) {
		t.Fatalf("the stopped Run still carried out its approved action: %q, %v", effect, err)
	}
}

// recoveringMCPRun is a Run whose approval was accepted before a crash and whose
// Tools come from an MCP server that is still connecting.
type recoveringMCPRun struct {
	host         *Instance
	info         protocol.ServerInfo
	home         string
	id           string
	unrelatedID  string
	inputItemID  string
	upstream     *heldMCPReconnect
	enteredModel <-chan struct{}
	releaseModel func()
}

func startRecoveringMCPRun(t *testing.T, restoredTool string) recoveringMCPRun {
	t.Helper()
	upstream := newHeldMCPReconnect(t, restoredTool)
	runnerDir := disttest.TempDirectory(t)
	runner := testsupport.StartRecoveryRunner(t, testsupport.CurrentDistribution(t), runnerDir)
	probe := filepath.Join(t.TempDir(), "unrelated-run")
	home, stores := acceptedCrashStores(t, crashAtAcceptance,
		acceptedCrashMCPEnv+"="+upstream.url, acceptedCrashMCPRunnerEnv+"="+runnerDir, acceptedRecoveryProbeEnv+"="+probe)
	unrelatedID, err := os.ReadFile(probe)
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := stores.AcceptedContinuations.List(t.Context())
	if err != nil || len(accepted) != 1 {
		t.Fatalf("process did not commit the original Resume: %+v, %v", accepted, err)
	}
	upstream.cold.Store(true)
	model, enteredModel, releaseModel := holdRecoveryReply(acceptedCrashModel(t, home))
	cfg := protocolRuntimeConfigWithRunner(t, stores, model, runner)
	cfg.approvalMode = approval.ModeSafe
	host, err := assemble(t.Context(), cfg, newRuntimeLifetime(t.Context(), cfg.resources), buildToolEnvironment)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		upstream.release()
		releaseModel()
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	info := protocol.ServerInfo{
		Build:      "0.0.0-test",
		InstanceID: testsupport.RuntimeInstanceID,
	}
	startup, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	started := make(chan error, 1)
	go func() {
		started <- host.start(startup, info, stores.ValidateDirectory)
	}()
	select {
	case err := <-started:
		if err != nil {
			t.Fatalf("startup while restoring the original MCP source: %v", err)
		}
	case <-startup.Done():
		t.Fatal("Runtime startup waited for the original MCP handshake")
	}
	waitForSignal(t, upstream.connecting, "the original MCP handshake to reach the held transport")
	return recoveringMCPRun{
		host: host, info: info, home: home, id: accepted[0].RootRunID().String(), unrelatedID: string(unrelatedID),
		inputItemID: accepted[0].InputItemID.String(), upstream: upstream, enteredModel: enteredModel, releaseModel: releaseModel,
	}
}

func (r recoveringMCPRun) lookup(t *testing.T, id string) protocol.GetRunRequest {
	t.Helper()
	request, found := findRun(t, func(ctx context.Context, in protocol.ListRunsRequest) (*protocol.Page[protocol.Run], error) {
		return r.host.Endpoint().Call[protocol.ListRunsRequest, *protocol.Page[protocol.Run]](ctx, delivery.RunsList, in, protocol.CommandOptions{})
	}, id)
	if !found {
		t.Fatalf("missing run %s in catalog", id)
	}
	return request
}

func testAcceptedContinuationMCPStartup(t *testing.T, restoredTool string, outcome runoutcome.Kind) {
	t.Helper()
	f := startRecoveringMCPRun(t, restoredTool)
	host, id, home, upstream := f.host, f.id, f.home, f.upstream
	ctx := acceptedCrashContext(t)
	endpoint := host.Endpoint()
	get := f.lookup(t, id)
	readRun := func(ctx context.Context) (*protocol.RunDetail, error) {
		return endpoint.Call[protocol.GetRunRequest, *protocol.RunDetail](ctx, delivery.RunsGet, get, protocol.CommandOptions{})
	}
	held, err := readRun(ctx)
	if err != nil || held.Run.Status != protocol.RunStatusRunning || !held.Run.Recovering || held.Run.Actions.Steer.Allowed {
		t.Fatalf("the original Segment lost ownership while its source was connecting: %+v, %v", held, err)
	}
	client := connectRunObserver(t, host, f.info)
	target := protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: get.SessionID}, Previews: new(false)}

	steer := protocol.SteerRunRequest{
		SessionKey: get.SessionKey, RootRunID: id, Condition: "unissued",
		Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Inspect the finished effect."}},
	}
	steerKey := protocol.CommandOptions{IdempotencyKey: "steer-recovering-segment"}
	stopRun := protocol.CancelRunRequest{SessionKey: get.SessionKey, RunID: id, Condition: "unissued", Reason: "Stop after the approved effect."}
	stopKey := protocol.CommandOptions{IdempotencyKey: "cancel-recovering-segment"}
	if outcome == runoutcome.Canceled {
		if _, err := client.SteerRun(ctx, steer, steerKey); !errors.Is(err, protocol.ErrConditionStale) {
			t.Errorf("steer while the exact Segment was recovering = %v, want condition_stale", err)
		}
		if _, err := client.CancelRun(ctx, stopRun, stopKey); !errors.Is(err, protocol.ErrConditionStale) {
			t.Errorf("cancel without an issued condition while recovering = %v, want condition_stale", err)
		}
	}
	detaching, detach := context.WithCancel(ctx)
	defer detach()
	first, detached, err := client.WatchSession(detaching, target)
	if err != nil || first.View == nil || first.View.Info.Current.Active == nil || first.View.Info.Current.Active.ID != id || !first.View.Info.Current.Active.Recovering {
		t.Fatalf("inspect recovering run: %+v, %v", first, err)
	}
	detach()
	for _, err := range detached {
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("detach recovering observation: %v", err)
		}
	}
	unrelated, err := endpoint.Call[protocol.GetRunRequest, *protocol.RunDetail](ctx, delivery.RunsGet,
		f.lookup(t, f.unrelatedID), protocol.CommandOptions{})
	if err != nil || unrelated.Run.Outcome == nil || unrelated.Run.Outcome.Kind != runoutcome.Lost {
		t.Fatalf("the connecting source blocked recovery of an unrelated Run: %+v, %v", unrelated, err)
	}
	watching, stopWatching := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer stopWatching()
	target.After = first.View.Cursor
	resumed, changes, err := client.WatchSession(watching, target)
	if err != nil || resumed.Kind != protocol.WatchReplay || resumed.After != target.After {
		t.Fatalf("resume session observation: %+v, %v", resumed, err)
	}
	upstream.release()
	if outcome == runoutcome.Canceled {
		waitForSignal(t, f.enteredModel, "the restored model call after the approved effect")
		live, err := client.GetRun(ctx, get)
		if err != nil || live.Run.Actions.Steer.Condition == nil || live.Run.Actions.Cancel.Condition == nil {
			t.Fatalf("read steerable run: %+v %v", live, err)
		}
		steer.Condition = live.Run.Actions.Steer.Condition.Token
		steerKey.IdempotencyKey = "steer-restored-run-after-new-condition"
		admitted, err := client.SteerRun(ctx, steer, steerKey)
		if err != nil || admitted.UserItemID == "" {
			t.Fatalf("retry steer on the restored Segment = %+v, %v", admitted, err)
		}
		stopRun.Condition = live.Run.Actions.Cancel.Condition.Token
		stopKey.IdempotencyKey = "stop-restored-run-after-new-condition"
		canceled, err := client.CancelRun(ctx, stopRun, stopKey)
		if err != nil || canceled.RunID != id || canceled.State != protocol.CancellationAlreadyEnded || canceled.Outcome == nil || canceled.Outcome.Kind != runoutcome.Canceled || canceled.Outcome.Detail != stopRun.Reason {
			t.Fatalf("cancel restored run = %+v, %v", canceled, err)
		}
		replayed, err := client.SteerRun(ctx, steer, steerKey)
		if err != nil || *replayed != *admitted {
			t.Fatalf("steer acceptance changed after cancel = %+v, %v", replayed, err)
		}
	}
	f.releaseModel()
	cursor := resumed.After
	observed := false
	for event, err := range changes {
		if err != nil || event.Reset != nil {
			t.Fatalf("observe reattached run: %+v, %v", event, err)
		}
		if event.Change == nil {
			continue
		}
		if event.Change.Previous != cursor {
			t.Fatalf("session update skipped the last observed position")
		}
		cursor = event.Change.Cursor
		current := event.Change.Info.Current
		if current.Latest != nil && current.Latest.ID == id && current.Latest.Outcome != nil {
			if current.Active != nil || current.Latest.Outcome.Kind != outcome || (outcome == runoutcome.Canceled && current.Latest.Outcome.Detail != stopRun.Reason) {
				t.Fatalf("unexpected restored outcome: %+v", current)
			}
			observed = true
			break
		}
	}
	if !observed {
		t.Fatalf("HTTP observation ended before the restored run settled: %v", context.Cause(watching))
	}
	finished, err := readRun(ctx)
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != outcome {
		t.Fatalf("terminal Run after the original connection settled = %+v, %v, want %s", finished, err, outcome)
	}
	effect, err := os.ReadFile(filepath.Join(home, "effect.txt"))
	switch outcome {
	case runoutcome.Completed, runoutcome.Canceled:
		if err != nil || string(effect) != "executed" {
			t.Fatalf("committed approval produced effect %q, %v", effect, err)
		}
	case runoutcome.Lost:
		if !os.IsNotExist(err) {
			t.Fatalf("a different catalog let the approval produce effect %q, %v", effect, err)
		}
	}
	request := originalResponse(t, home)
	replay := endpoint.Invoke(ctx, delivery.RunsRespond, request, runCommandOptions(endpoint, acceptedCommandKey))
	if replay.Failure != nil {
		t.Fatalf("replay the original acceptance: %v", replay.Failure)
	}
	reply := replay.Value.(*protocol.Responded)
	if reply.RootRunID != id || len(reply.Resolutions) != 1 || reply.Resolutions[0].RequestID != request.Answers[0].RequestID || reply.Delivery == nil || reply.Delivery.UserItemID != f.inputItemID {
		t.Fatalf("Resume receipt changed across recovery: %+v", reply)
	}
	if replay.Events != nil {
		t.Fatal("acceptance replay opened an observation")
	}
}

func holdUnrelatedModelCall(model chat.Model, started chan<- struct{}) chat.Model {
	return delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		for _, message := range request.Messages {
			if message.Role == chat.RoleUser && message.Text() == unrelatedRecoveryProbePrompt {
				close(started)
				<-ctx.Done()
				return nil, context.Cause(ctx)
			}
		}
		return model.Call(ctx, request)
	})}
}

func startUnrelatedRecoveryProbe(t *testing.T, api *protocolFixture, home, probe string, started <-chan struct{}) {
	t.Helper()
	workspace := filepath.Join(home, "unrelated-workspace")
	if err := os.Mkdir(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx := acceptedCrashContext(t)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, workspace), Title: "Unrelated model call",
	}})
	if err != nil {
		t.Fatal(err)
	}
	run, _, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: unrelatedRecoveryProbePrompt}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, started, "the unrelated model call")
	if err := os.WriteFile(probe, []byte(run.RunID), 0o600); err != nil {
		t.Fatal(err)
	}
}

func holdRecoveryReply(model chat.Model) (chat.Model, <-chan struct{}, func()) {
	entered := make(chan struct{})
	enter := sync.OnceFunc(func() { close(entered) })
	release := make(chan struct{})
	waiting := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		if slices.ContainsFunc(request.Messages, func(message chat.Message) bool { return message.Role == chat.RoleTool }) {
			enter()
			select {
			case <-release:
			case <-ctx.Done():
				return nil, &invocation.Failure{Kind: invocation.FailureNotExecuted, Cause: context.Cause(ctx)}
			}
		}
		return model.Call(ctx, request)
	})}
	return waiting, entered, sync.OnceFunc(func() { close(release) })
}

func connectRunObserver(t *testing.T, host *Instance, serverInfo protocol.ServerInfo) *runtimeclient.Client {
	t.Helper()
	const token = "recovery-observer-test-token"
	server, err := runtimehttp.NewServer(runtimehttp.Config{
		Endpoint: host.Endpoint(), PluginControl: host.PluginControl(),
		Addr: "127.0.0.1:0", ServerInfo: serverInfo, LocalToken: token,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	remote := httptest.NewServer(server.Handler())
	t.Cleanup(remote.Close)
	client, err := runtimeclient.Connect(t.Context(), runtimeclient.RemoteConfig{Endpoint: remote.URL, Token: token})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	return client
}

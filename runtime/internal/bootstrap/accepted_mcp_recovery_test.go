package bootstrap

import (
	"context"
	"errors"
	"iter"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	runtimeclient "github.com/Tangerg/flame/packages/go-sdk/client"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runevent"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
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

func (r *poMCPRuntime) registerContinuationMCP(url string) protocol.MCPServerID {
	r.t.Helper()
	installExternalConnector(r)
	server := r.createUserServer(protocol.MCPServerCandidate{
		Name:             "accepted-continuation-source",
		Enabled:          true,
		Connection:       protocol.MCPConnectionInput{Type: protocol.MCPTransportStreamableHTTP, URL: url},
		HandshakeTimeout: protocol.MCPHandshakeTimeout{Type: protocol.MCPHandshakeUnbounded},
	}, "register-continuation-source")
	r.poMCPTools(&server, continuationMCPToolReady)
	return server
}

func continuationMCPToolReady(tools []protocol.MCPTool) bool {
	return len(tools) == 1 && tools[0].Name == acceptedCrashMCPTool
}

func TestAcceptedContinuationKeepsOwnershipWhileMCPReconnects(t *testing.T) {
	t.Run("original_catalog", func(t *testing.T) {
		testAcceptedContinuationMCPStartup(t, acceptedCrashMCPTool, protocol.OutcomeCompleted)
	})
	t.Run("changed_catalog", func(t *testing.T) {
		testAcceptedContinuationMCPStartup(t, "replacement_continuation_probe", protocol.OutcomeLost)
	})
	t.Run("controls_after_reattachment", func(t *testing.T) {
		testAcceptedContinuationMCPStartup(t, acceptedCrashMCPTool, protocol.OutcomeCanceled)
	})
}

func testAcceptedContinuationMCPStartup(t *testing.T, restoredTool string, outcome protocol.RunOutcomeType) {
	t.Helper()
	upstream := newHeldMCPReconnect(t, restoredTool)
	defer upstream.release()

	runnerDir := testsupport.TempDirectory(t)
	runner := externalMCPRunner(t, runnerDir)
	if _, err := runner.Identity(t.Context()); err != nil {
		t.Fatal(err)
	}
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
	id := accepted[0].RootRunID().String()
	original := accepted[0].Segments[len(accepted[0].Segments)-1]
	upstream.cold.Store(true)
	model, enteredModel, releaseModel := holdRecoveryReply(acceptedCrashModel(t, home))
	defer releaseModel()
	cfg := protocolRuntimeConfig(t, stores, model)
	cfg.approvalMode = approval.ModeSafe
	cfg.processRunner = runner
	runtimeCtx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	host, err := assemble(t.Context(), cfg, newRuntimeLifetime(runtimeCtx, cfg.resources), buildToolEnvironment)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	info := protocol.ServerInfo{
		Name: "accepted-mcp-test", Version: "0.0.0-test",
		InstanceID:       testsupport.RuntimeInstanceID,
		DefaultWorkspace: protocol.WorkspaceRef{Path: home}, Home: home,
	}
	startup, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	started := make(chan error, 1)
	go func() {
		started <- host.start(startup, runtimeCtx, stop, info, testsupport.IdempotencyNamespace, stores.ValidateDirectory)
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
	ctx := acceptedCrashContext(t)
	endpoint := host.Endpoint()
	get := protocol.GetRunRequest{RunID: id}
	readRun := func(ctx context.Context) (*protocol.RunRef, error) {
		return endpoint.Call[protocol.GetRunRequest, *protocol.RunRef](ctx, delivery.RunsGet, get, protocol.CallMetadata{})
	}
	held, err := readRun(ctx)
	if err != nil || held.Status != protocol.RunStatusRunning || held.ActiveSegmentID != original.SegmentID.String() {
		t.Fatalf("the original Segment lost ownership while its source was connecting: %+v, %v", held, err)
	}
	client, arriving := connectRecoveryObserver(t, host)
	target := protocol.SubscribeRunRequest{RunID: id, SegmentID: original.SegmentID.String(), Snapshot: true}
	options := protocol.RunSubscriptionOptions{RequestMeta: acceptedCommandOptions().RequestMeta}
	steer := protocol.SteerRunRequest{
		RunID: id, ExpectedSegmentID: target.SegmentID,
		Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Inspect the finished effect."}},
	}
	steerKey := protocol.CommandOptions{IdempotencyKey: "steer-recovering-segment", RequestMeta: options.RequestMeta}
	stopRun := protocol.CancelRunRequest{RunID: id, Reason: "Stop after the approved effect."}
	stopKey := protocol.CommandOptions{IdempotencyKey: "cancel-recovering-segment", RequestMeta: options.RequestMeta}
	if outcome == protocol.OutcomeCanceled {
		if _, err := client.SteerRun(ctx, steer, steerKey); !errors.Is(err, protocol.ErrSessionBusy) {
			t.Errorf("steer while the exact Segment was recovering = %v, want session_busy", err)
		}
		if _, err := client.CancelRun(ctx, stopRun, stopKey); !errors.Is(err, protocol.ErrSessionBusy) {
			t.Errorf("cancel while the exact Segment was recovering = %v, want session_busy", err)
		}
	}
	detaching, detach := context.WithTimeout(ctx, 150*time.Millisecond)
	defer detach()
	if _, _, err := client.SubscribeRun(detaching, target, options); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("observing the recovering Segment with a caller deadline returned %v", err)
	}
	waitForSignal(t, arriving, "the detached HTTP observation")
	unrelated, err := endpoint.Call[protocol.GetRunRequest, *protocol.RunRef](ctx, delivery.RunsGet,
		protocol.GetRunRequest{RunID: string(unrelatedID)}, protocol.CallMetadata{})
	if err != nil || unrelated.Outcome == nil || unrelated.Outcome.Type != protocol.OutcomeLost {
		t.Fatalf("the connecting source blocked recovery of an unrelated Run: %+v, %v", unrelated, err)
	}
	watching, stopWatching := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer stopWatching()
	type observation struct {
		reply  *protocol.SubscribeRunResponse
		events iter.Seq2[protocol.RunEvent, error]
		err    error
	}
	opened := make(chan observation, 1)
	go func() {
		reply, events, err := client.SubscribeRun(watching, target, options)
		opened <- observation{reply, events, err}
	}()
	waitForSignal(t, arriving, "the waiting HTTP observation")
	upstream.release()
	select {
	case stream := <-opened:
		if outcome == protocol.OutcomeLost {
			if !errors.Is(stream.err, protocol.ErrRunFinished) {
				t.Fatalf("unrestorable Segment observation = %v, want finished", stream.err)
			}
			break
		}
		if stream.err != nil {
			t.Fatal(stream.err)
		}
		reply := stream.reply
		if reply.RunID != id || reply.SegmentID != target.SegmentID || reply.Snapshot == nil ||
			!slices.ContainsFunc(reply.Snapshot.Runs, func(run protocol.RunRef) bool {
				return run.ID == id && run.ActiveSegmentID == target.SegmentID && run.Status == protocol.RunStatusRunning
			}) {
			t.Fatalf("subscription opened on a different Segment: %+v", reply)
		}
		if outcome == protocol.OutcomeCanceled {
			waitForSignal(t, enteredModel, "the restored model call after the approved effect")
			admitted, err := client.SteerRun(ctx, steer, steerKey)
			if err != nil || admitted.UserItemID == "" {
				t.Fatalf("retry steer on the restored Segment = %+v, %v", admitted, err)
			}
			canceled, err := client.CancelRun(ctx, stopRun, stopKey)
			if err != nil || canceled.Run.ID != id || canceled.Run.Outcome == nil ||
				canceled.Run.Outcome.Type != protocol.OutcomeCanceled || canceled.Run.Outcome.Detail != stopRun.Reason {
				t.Fatalf("retry cancel on the restored Segment = %+v, %v", canceled, err)
			}
			replayed, err := client.SteerRun(ctx, steer, steerKey)
			if err != nil || *replayed != *admitted {
				t.Fatalf("steer acceptance changed after cancel = %+v, %v", replayed, err)
			}
		}
		releaseModel()
		events := waitForRunEvents(t, collectRunEvents(stream.events), "the resumed HTTP observation")
		if !slices.ContainsFunc(events, func(event protocol.RunEvent) bool {
			return event.RunID == id && event.SegmentID == target.SegmentID && event.Event.Type == runevent.SegmentFinished
		}) {
			t.Fatal("the restored stream omitted its terminal event")
		}
	case <-watching.Done():
		t.Fatal("the HTTP observation did not follow the restored Segment")
	}
	finished, err := readRun(ctx)
	if err != nil || finished.Outcome == nil || finished.Outcome.Type != outcome {
		t.Fatalf("terminal Run after the original connection settled = %+v, %v, want %s", finished, err, outcome)
	}
	effect, err := os.ReadFile(filepath.Join(home, "effect.txt"))
	switch outcome {
	case protocol.OutcomeCompleted, protocol.OutcomeCanceled:
		if err != nil || string(effect) != "executed" {
			t.Fatalf("committed approval produced effect %q, %v", effect, err)
		}
	case protocol.OutcomeLost:
		if !os.IsNotExist(err) {
			t.Fatalf("a different catalog let the approval produce effect %q, %v", effect, err)
		}
	}
	request := acceptedResumeRequest(id, accepted[0].Pending.Bindings[0].InterruptItemID.String())
	replay := endpoint.Invoke(ctx, delivery.RunsResume, request, acceptedCommandOptions())
	if replay.Failure != nil {
		t.Fatalf("replay the original acceptance: %v", replay.Failure)
	}
	reply := replay.Value.(*protocol.ResumeRunResponse)
	if reply.RunID != id || reply.SegmentID != original.SegmentID.String() || reply.UserItemID == nil || *reply.UserItemID != accepted[0].InputItemID.String() {
		t.Fatalf("Resume receipt changed across recovery: %+v", reply)
	}
	for event, err := range replay.Events {
		t.Fatalf("acceptance replay returned execution work: %+v, %v", event, err)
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

func startUnrelatedRecoveryProbe(t *testing.T, api *delivery.Handler, home, probe string, started <-chan struct{}) {
	t.Helper()
	workspace := filepath.Join(home, "unrelated-workspace")
	if err := os.Mkdir(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx := acceptedCrashContext(t)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		Workspace: &protocol.WorkspaceRef{Path: workspace}, Title: "Unrelated model call",
	})
	if err != nil {
		t.Fatal(err)
	}
	run, _, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: unrelatedRecoveryProbePrompt}},
	})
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

func connectRecoveryObserver(t *testing.T, host *Instance) (*runtimeclient.Client, <-chan struct{}) {
	t.Helper()
	const token = "recovery-observer-test-token"
	server, err := runtimehttp.NewServer(runtimehttp.Config{
		Endpoint: host.Endpoint(), PluginControl: host.PluginControl(),
		Addr: "127.0.0.1:0", ServerInfo: host.ServerInfo(), Authentication: mustLocalToken(t, token),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	arriving := make(chan struct{}, 2)
	handler := server.Handler()
	method := runtimehttp.Contract().Headers.Method
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(method) == delivery.RunsSubscribe.String() {
			arriving <- struct{}{}
		}
		handler.ServeHTTP(w, r)
	}))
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
	return client, arriving
}

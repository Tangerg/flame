package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/scope/core/chat"
)

const acceptedCrashMCPEnv = "FLAME_TEST_ACCEPTED_MCP_URL"
const acceptedCrashMCPRunnerEnv = "FLAME_TEST_ACCEPTED_MCP_RUNNER"
const acceptedCrashMCPTool = "accepted_continuation_probe"
const acceptedRecoveryProbeEnv = "FLAME_TEST_ACCEPTED_RECOVERY_PROBE"
const unrelatedRecoveryProbePrompt = "Wait for the interrupted model call."

type heldMCPReconnect struct {
	url        string
	cold       atomic.Bool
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
	cfg := protocolRuntimeConfig(t, stores, acceptedCrashModel(t, home))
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
	unrelated, err := endpoint.Call[protocol.GetRunRequest, *protocol.RunRef](ctx, delivery.RunsGet,
		protocol.GetRunRequest{RunID: string(unrelatedID)}, protocol.CallMetadata{})
	if err != nil || unrelated.Outcome == nil || unrelated.Outcome.Type != protocol.OutcomeLost {
		t.Fatalf("the connecting source blocked recovery of an unrelated Run: %+v, %v", unrelated, err)
	}
	watching, stopWatching := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer stopWatching()
	subscription := endpoint.Invoke(watching, delivery.RuntimeSubscribe, protocol.RuntimeSubscribeRequest{
		Topics: []protocol.RuntimeTopic{protocol.TopicRunsChanged},
	}, protocol.CallMetadata{RequestMeta: acceptedCommandOptions().RequestMeta})
	if subscription.Failure != nil {
		t.Fatal(subscription.Failure)
	}
	upstream.release()
	var finished *protocol.RunRef
	for value, err := range subscription.Events {
		if err != nil {
			t.Fatal(err)
		}
		event := value.(protocol.RuntimeEvent)
		if event.Type != protocol.RuntimeResync && !slices.Contains(event.RunIDs, id) {
			continue
		}
		current, err := readRun(watching)
		if err != nil {
			t.Fatal(err)
		}
		if current.Status == protocol.RunStatusFinished {
			finished = current
			break
		}
	}
	if finished == nil || finished.Outcome == nil || finished.Outcome.Type != outcome {
		t.Fatalf("terminal Run after the original connection settled = %+v, want %s", finished, outcome)
	}
	effect, err := os.ReadFile(filepath.Join(home, "effect.txt"))
	switch outcome {
	case protocol.OutcomeCompleted:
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

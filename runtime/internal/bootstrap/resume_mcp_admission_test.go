package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestColdResumeWaitsForItsOriginalMCPBeforeAcceptance(t *testing.T) {
	t.Run("automatic", func(t *testing.T) {
		testColdResumeWithOriginalMCP(t, false)
	})
	t.Run("reconnect_after_directory_failure", func(t *testing.T) {
		testColdResumeWithOriginalMCP(t, true)
	})
}

func testColdResumeWithOriginalMCP(t *testing.T, breakDirectory bool) {
	upstream := newHeldMCPReconnect(t, acceptedCrashMCPTool)
	defer upstream.release()
	cfg := testRuntimeConfig(t)
	home := cfg.stores.DataDirectory
	cfg.approvalMode = approval.ModeSafe
	cfg.modelProviders = scriptedProviders{model: acceptedCrashModel(t, home)}
	r := poMCPOpen(t, cfg)
	server, connector := r.registerContinuationMCP(upstream.url)
	ctx := acceptedCrashContext(t)
	session, err := r.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		Title:       "Resume with the original MCP catalog",
		WorkspaceID: testWorkspaceID(t, r.api, home),
	}})
	if err != nil {
		t.Fatal(err)
	}
	run, events, err := r.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Pause for the approval."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "the original Run to pause")
	pending, err := r.api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: run.RunID})
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("Run has no approval to resume: %+v, %v", pending, err)
	}
	itemID := pending.Data[0].ItemID
	request := acceptedResumeRequest(t, ctx, r.api, pending.Data[0])
	r.close()
	if breakDirectory {
		store := connectorStore(t, home, connector.ID)
		if _, err := store.ExecContext(ctx, `INSERT INTO entries(name,revision,grant,enabled,description,handshake_ms)
			VALUES ('broken-entry','','missing',0,'',5000)`); err != nil {
			t.Fatal(err)
		}
	}
	upstream.cold.Store(true)
	r = reopenPluginRuntime(t, r, &cfg)
	if breakDirectory {
		if _, err := r.api.query[*protocol.Page[protocol.MCPServer]](ctx, "mcp.servers", protocol.ListMCPServersRequest{}); !errors.Is(err, protocol.ErrInvalidParams) {
			t.Fatalf("listing the malformed directory: %v", err)
		}
		r.must(delivery.MCPServersReconnect, r.serverTarget(server), "reconnect-original-connector")
	}
	waitForSignal(t, upstream.connecting, "the original MCP source to reach the held connection")
	options := runCommandOptions(r.Endpoint(), acceptedCommandKey)
	where := protocol.GetCommandRequest{Key: options.IdempotencyKey}
	requireDeferred := func(phase string) {
		t.Helper()
		refused := r.Endpoint().Invoke(ctx, delivery.RunsRespond, request, options)
		if !errors.Is(refused.Failure, protocol.ErrServerUnavailable) || refused.Failure.Problem().Recovery != protocol.RecoverWait {
			state, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, run.RunID))
			t.Fatalf("%s: Resume = %v (%v), want a temporary refusal; Run = %+v, %v", phase, refused.Failure, errors.Unwrap(refused.Failure), state, err)
		}
		receipt, err := r.Endpoint().Call[protocol.GetCommandRequest, *protocol.CommandLookup](ctx, delivery.CommandsGet, where, protocol.CommandOptions{})
		if err != nil || receipt.State != "absent" {
			t.Fatalf("%s: temporary source wait committed an acceptance: %+v, %v", phase, receipt, err)
		}
		pending, err := r.api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: run.RunID})
		if err != nil || len(pending.Data) != 1 || pending.Data[0].ItemID != itemID {
			t.Fatalf("%s: temporary source wait consumed the original approval: %+v, %v", phase, pending, err)
		}
	}

	requireDeferred("connecting")
	upstream.refusing.Store(true)
	upstream.release()
	waitForMCPDialFailure(t, ctx, r, server)
	requireDeferred("handshake failed")
	upstream.refusing.Store(false)
	r.must(delivery.MCPServersReconnect, r.serverTarget(server), "reconnect-after-temporary-failure")
	r.awaitTool(server, acceptedCrashMCPTool)
	resumed := r.Endpoint().Invoke(ctx, delivery.RunsRespond, request, options)
	if resumed.Failure != nil {
		t.Fatalf("Resume after the original source connects: %v", resumed.Failure)
	}
	waitForProtocolRunTerminal(t, ctx, r.api, request.RootRunID)
	finished, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, run.RunID))
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("the original Run did not complete: %+v, %v", finished, err)
	}
	effect, err := os.ReadFile(filepath.Join(home, "effect.txt"))
	if err != nil || string(effect) != "executed" {
		t.Fatalf("approval produced %q, %v", effect, err)
	}
}

func waitForMCPDialFailure(t *testing.T, ctx context.Context, r *poMCPRuntime, id string) {
	t.Helper()
	status := r.waitServerState(ctx, id, protocol.MCPServerFailed)
	if status.Problem == nil || status.Problem.Code != string(protocol.MCPStatusDialFailed) {
		t.Fatalf("MCP source failure = %+v, want %s", status, protocol.MCPStatusDialFailed)
	}
}

package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestColdResumeWaitsForItsOriginalMCPBeforeAcceptance(t *testing.T) {
	upstream := newHeldMCPReconnect(t, acceptedCrashMCPTool)
	defer upstream.release()
	cfg := poMCPConfig(t)
	home := cfg.stores.DataDirectory
	model, err := chatclient.New(acceptedCrashModel(t, home))
	if err != nil {
		t.Fatal(err)
	}
	cfg.approvalMode = approval.ModeSafe
	cfg.modelProviders = testChatResolver(model)
	r := poMCPOpen(t, cfg)
	server := r.registerContinuationMCP(upstream.url)
	ctx := acceptedCrashContext(t)
	session, err := r.api.CreateSession(ctx, protocol.CreateSessionRequest{
		Title:     "Resume with the original MCP catalog",
		Workspace: &protocol.WorkspaceRef{Path: home},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, events, err := r.api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Pause for the approval."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "the original Run to pause")
	pending, err := r.api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: run.RunID})
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
		t.Fatalf("Run has no approval to resume: %+v, %v", pending, err)
	}
	itemID := pending.Data[0].Interrupts[0].ItemID
	request := acceptedResumeRequest(run.RunID, itemID)
	r.close()
	upstream.cold.Store(true)
	r = reopenPluginRuntime(t, r, &cfg)
	waitForSignal(t, upstream.connecting, "the original MCP source to reach the held connection")
	discovery, err := r.api.Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	options := acceptedCommandOptions()
	options.IdempotencyNamespace = discovery.Capabilities.Limits.Idempotency.Namespace
	refused := r.endpoint.Invoke(ctx, delivery.RunsResume, request, options)
	if refused.Failure == nil || !errors.Is(refused.Failure, protocol.ErrPluginUnavailable) {
		t.Fatalf("Resume with a connecting original source = %v, want a temporary refusal", refused.Failure)
	}
	where := protocol.GetRunAcceptanceRequest{
		Namespace: options.IdempotencyNamespace, Key: options.IdempotencyKey, Operation: protocol.RunCommandResume,
	}
	receipt, err := r.endpoint.Call[protocol.GetRunAcceptanceRequest, *protocol.RunAcceptance](ctx, delivery.RunsGetAcceptance, where, protocol.CallMetadata{})
	if err != nil || receipt.Type != protocol.RunAcceptanceNotRecorded {
		t.Fatalf("temporary source wait committed an acceptance: %+v, %v", receipt, err)
	}
	pending, err = r.api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: run.RunID})
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 || pending.Data[0].Interrupts[0].ItemID != itemID {
		t.Fatalf("temporary source wait consumed the original approval: %+v, %v", pending, err)
	}

	upstream.release()
	r.poMCPTools(&server, continuationMCPToolReady)
	resumed := r.endpoint.Invoke(ctx, delivery.RunsResume, request, options)
	if resumed.Failure != nil {
		t.Fatalf("Resume after the original source connects: %v", resumed.Failure)
	}
	for _, err := range resumed.Events {
		if err != nil {
			t.Fatal(err)
		}
	}
	finished, err := r.api.GetRun(ctx, protocol.GetRunRequest{RunID: run.RunID})
	if err != nil || finished.Outcome == nil || finished.Outcome.Type != protocol.OutcomeCompleted {
		t.Fatalf("the original Run did not complete: %+v, %v", finished, err)
	}
	effect, err := os.ReadFile(filepath.Join(home, "effect.txt"))
	if err != nil || string(effect) != "executed" {
		t.Fatalf("approval produced %q, %v", effect, err)
	}
}

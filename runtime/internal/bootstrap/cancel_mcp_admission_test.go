package bootstrap

import (
	"errors"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestWaitingChildCancellationCanRetryWhenItsOriginalMCPConnects(t *testing.T) {
	upstream := newHeldMCPReconnect(t, acceptedCrashMCPTool)
	defer upstream.release()
	cfg := testRuntimeConfig(t)
	model, err := chatclient.New(singleWaitingChildModel(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(model)
	r := poMCPOpen(t, cfg)
	server := r.registerContinuationMCP(upstream.url)
	meta := waitingChildCancellationMeta()
	ctx := delivery.WithRequestMeta(t.Context(), meta)
	session, err := r.api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "Cancel a waiting child"})
	if err != nil {
		t.Fatal(err)
	}
	opening, events, err := r.api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Delegate one question."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "the child to park")
	pending, err := r.api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: opening.RunID})
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
		t.Fatalf("there is no original waiting child: %+v, %v", pending, err)
	}
	interruption := pending.Data[0].Interrupts[0]
	if interruption.RunID == opening.RunID {
		t.Fatal("the root Run asked the child's question")
	}
	request := protocol.CancelRunRequest{RunID: interruption.RunID, Reason: waitingChildRecoveryReason}
	options := protocol.CallMetadata{RequestMeta: meta, IdempotencyKey: waitingChildRecoveryKey}

	r.close()
	upstream.cold.Store(true)
	r = reopenPluginRuntime(t, r, &cfg)
	waitForSignal(t, upstream.connecting, "the original MCP handshake to enter the held transport")
	result := r.Endpoint().Invoke(ctx, delivery.RunsCancel, request, options)
	if result.Failure == nil {
		t.Fatalf("cancellation was admitted while the original source was still connecting: %+v", result.Value)
	}
	firstFailure := result.Failure
	stillOpen, err := r.api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: opening.RunID})
	if err != nil || len(stillOpen.Data) != 1 || len(stillOpen.Data[0].Interrupts) != 1 || stillOpen.Data[0].Interrupts[0].ItemID != interruption.ItemID {
		t.Fatalf("a pre-admission refusal changed the waiting tree: %+v, %v", stillOpen, err)
	}

	upstream.release()
	r.poMCPTools(&server, continuationMCPToolReady)
	result = r.Endpoint().Invoke(ctx, delivery.RunsCancel, request, options)
	if result.Failure != nil {
		t.Fatalf("original key replayed the transient failure after the source connected: before=%v, after=%v", firstFailure, result.Failure)
	}
	if !errors.Is(firstFailure, protocol.ErrPluginUnavailable) {
		t.Fatalf("the pre-admission failure category was %v, want plugin unavailable", firstFailure)
	}
	canceled := result.Value.(*protocol.CancelRunResponse)
	if canceled.Type != protocol.CancelRunChild || canceled.Run.ID != interruption.RunID || canceled.Run.Outcome == nil || canceled.Run.Outcome.Type != runoutcome.Canceled {
		t.Fatalf("retry did not cancel the original child: %+v", canceled)
	}
	waitForProtocolRunTerminal(t, ctx, r.api, opening.RunID)
	parent, err := r.api.GetRun(ctx, protocol.GetRunRequest{RunID: opening.RunID})
	if err != nil || parent.Outcome == nil || parent.Outcome.Type != runoutcome.Completed {
		t.Fatalf("parent did not continue after its child's cancellation: %+v, %v", parent, err)
	}
}

package bootstrap

import (
	"errors"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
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

	ctx := t.Context()
	session, err := r.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Cancel a waiting child"}})
	if err != nil {
		t.Fatal(err)
	}
	opening, events, err := r.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Delegate one question."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "the child to park")
	pending, err := r.api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: opening.RunID})
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("there is no original waiting child: %+v, %v", pending, err)
	}
	interruption := pending.Data[0]
	if interruption.RunID == opening.RunID {
		t.Fatal("the root Run asked the child's question")
	}
	request := cancelRequest(t, r.api, interruption.RunID, waitingChildRecoveryReason)
	options := protocol.CommandOptions{IdempotencyKey: waitingChildRecoveryKey}

	r.close()
	upstream.cold.Store(true)
	r = reopenPluginRuntime(t, r, &cfg)
	waitForSignal(t, upstream.connecting, "the original MCP handshake to enter the held transport")
	result := r.Endpoint().Invoke(ctx, delivery.RunsCancel, request, options)
	if result.Failure == nil {
		t.Fatalf("cancellation was admitted while the original source was still connecting: %+v", result.Value)
	}
	firstFailure := result.Failure
	stillOpen, err := r.api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: opening.RunID})
	if err != nil || len(stillOpen.Data) != 1 || stillOpen.Data[0].ItemID != interruption.ItemID {
		t.Fatalf("a pre-admission refusal changed the waiting tree: %+v, %v", stillOpen, err)
	}

	upstream.release()
	r.poMCPTools(&server, continuationMCPToolReady)
	result = r.Endpoint().Invoke(ctx, delivery.RunsCancel, request, options)
	if result.Failure != nil {
		t.Fatalf("original key replayed the transient failure after the source connected: before=%v, after=%v", firstFailure, result.Failure)
	}
	problem := firstFailure.Problem()
	if !errors.Is(firstFailure, protocol.ErrUnavailable) || problem.Recovery != protocol.RecoverWait || problem.Recorded == nil || *problem.Recorded {
		t.Fatalf("waiting for the original tool must leave cancellation unregistered and retryable: %+v", problem)
	}
	canceled := result.Value.(*protocol.Cancellation)
	if canceled.State != protocol.CancellationAlreadyEnded || canceled.RunID != interruption.RunID || canceled.Outcome == nil || canceled.Outcome.Kind != runoutcome.Canceled {
		t.Fatalf("retry did not cancel the original child: %+v", canceled)
	}
	waitForProtocolRunTerminal(t, ctx, r.api, opening.RunID)
	parent, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, opening.RunID))
	if err != nil || parent.Run.Outcome == nil || parent.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("parent did not continue after its child's cancellation: %+v, %v", parent, err)
	}
}

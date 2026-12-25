package bootstrap

import (
	"errors"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestWaitingChildCancellationWaitsForItsOriginalMCP(t *testing.T) {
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

	r.close()
	upstream.cold.Store(true)
	r = reopenPluginRuntime(t, r, &cfg)
	waitForSignal(t, upstream.connecting, "the original MCP handshake to enter the held transport")
	reply, err := stopRun(ctx, r.Instance, request, stopKey(waitingChildRecoveryKey))
	failure, ok := errors.AsType[protocol.Failure](err)
	if !ok || !errors.Is(failure, protocol.ErrServerUnavailable) || failure.Problem().Recovery != protocol.RecoverWait ||
		failure.Problem().Recorded == nil || !*failure.Problem().Recorded {
		t.Fatalf("the stop does not say that it waits for the original tools: %+v, %v", reply, err)
	}
	stillOpen, err := r.api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: opening.RunID})
	if err != nil || len(stillOpen.Data) != 1 || stillOpen.Data[0].ItemID != interruption.ItemID {
		t.Fatalf("the stop changed the waiting tree without its tools: %+v, %v", stillOpen, err)
	}

	upstream.release()
	r.poMCPTools(&server, continuationMCPToolReady)
	reply, err = stopRun(ctx, r.Instance, request, stopKey(waitingChildRecoveryKey))
	requireStopEnded(t, reply, err, interruption.RunID, runoutcome.Canceled, waitingChildRecoveryReason)
	waitForProtocolRunTerminal(t, ctx, r.api, opening.RunID)
	parent, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, opening.RunID))
	if err != nil || parent.Run.Outcome == nil || parent.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("parent did not continue after its child's cancellation: %+v, %v", parent, err)
	}
}

package bootstrap

import (
	"context"
	"sync"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestStartupRecoveryPreservesALiveModelEndpoint(t *testing.T) {
	cfg := testRuntimeConfig(t)
	cfg.maintenance = noMaintenance{}
	entered, permitResponse := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(permitResponse) })
	defer release()
	model := newReplyStub("The live model call completed.")
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		close(entered)
		select {
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		case <-permitResponse:
			return model.Call(ctx, request)
		}
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	host := assembleTestRuntime(t, cfg)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	api, err := protocolHandler(host, cfg.defaultWorkspacePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.bindEndpoint(api.handler, cfg.stores.Idempotency, cfg.stores.ValidateDirectory); err != nil {
		t.Fatal(err)
	}
	if err := host.publishHostServices(); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Live endpoint during startup"}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Complete this call."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	finished := events
	waitForSignal(t, entered, "the live model to enter its observed endpoint")
	calls, err := api.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", protocol.ListInvocationsRequest{SessionKey: started.SessionKey, RunID: started.RunID})
	if err != nil || len(calls.Data) != 1 {
		t.Fatalf("active Run model calls = %+v, %v", calls, err)
	}
	lookup := protocol.ListAttemptsRequest{CallID: calls.Data[0].ID}
	read := func() protocol.Attempt {
		t.Helper()
		values, err := api.query[*protocol.Page[protocol.Attempt]](ctx, "invocations.attempts", lookup)
		if err != nil || len(values.Data) != 1 {
			t.Fatalf("active Run did not expose one endpoint: %v", err)
		}
		return values.Data[0]
	}
	original := read()
	if original.State != protocol.AttemptReserved {
		t.Fatalf("physical endpoint %s state = %s, want reserved", original.ID, original.State)
	}
	if err := host.application.recoverUncertainExecutions(ctx); err != nil {
		t.Fatal(err)
	}
	if after := read(); after.ID != original.ID || after.State != protocol.AttemptReserved {
		t.Fatalf("startup recovery changed endpoint %s to %s in state %s: %+v", original.ID, after.ID, after.State, after.Problem)
	}
	release()
	awaitBoundary(t, finished, "the live Run to settle")
	settled := read()
	run, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || run.Run.Outcome == nil || run.Run.Outcome.Kind != runoutcome.Completed ||
		settled.ID != original.ID || settled.State != protocol.AttemptSucceeded || settled.Response == nil {
		t.Fatalf("live Run after recovery = %+v, %v, endpoint %s state = %s, response present = %t",
			run, err, settled.ID, settled.State, settled.Response != nil)
	}
}

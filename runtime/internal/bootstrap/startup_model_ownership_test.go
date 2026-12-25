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

func TestStartupRecoveryLeavesALiveModelCallOpen(t *testing.T) {
	cfg := testRuntimeConfig(t)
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
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Live model call during startup"}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Complete this call."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, entered, "the live model call")
	read := func() protocol.ModelCall {
		t.Helper()
		calls := api.modelCalls(t, started.SessionKey, started.RunID)
		if len(calls) != 1 {
			t.Fatalf("model calls of the live Run = %+v, want one", calls)
		}
		return calls[0]
	}
	original := read()
	if original.State != protocol.ModelCallStarted {
		t.Fatalf("live model call = %+v, want started", original)
	}
	if err := host.application.recoverUncertainExecutions(ctx); err != nil {
		t.Fatal(err)
	}
	if after := read(); after.ID != original.ID || after.State != protocol.ModelCallStarted {
		t.Fatalf("startup recovery changed model call %+v to %+v", original, after)
	}
	release()
	awaitBoundary(t, events, "the live Run to settle")
	settled := read()
	run, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || run.Run.Outcome == nil || run.Run.Outcome.Kind != runoutcome.Completed ||
		settled.ID != original.ID || settled.State != protocol.ModelCallCompleted || settled.Response == nil {
		t.Fatalf("live Run after recovery = %+v, %v, model call = %+v", run, err, settled)
	}
}

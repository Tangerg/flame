package bootstrap

import (
	"context"
	"sync"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestStartupRecoveryPreservesALiveModelEndpoint(t *testing.T) {
	cfg := runtimeConfigWithRequiredDeps(t)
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
	endpoint, err := delivery.NewEndpoint(api, delivery.EndpointConfig{
		Lifetime: host.lifetime.context, IdempotencyStore: cfg.stores.Idempotency,
		IdempotencyNamespace: cfg.stores.IdempotencyNamespace.String(), ValidateStorage: cfg.stores.ValidateDirectory,
	})
	if err != nil {
		t.Fatal(err)
	}
	host.lifetime.delivery = endpoint
	if err := host.application.publishCallbacks(endpoint); err != nil {
		t.Fatal(err)
	}
	ctx := protocolLifecycleContext(t.Context())
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "Live endpoint during startup"})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Complete this call."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	finished := collectRunEvents(events)
	waitForSignal(t, entered, "the live model to enter its observed endpoint")
	calls, err := api.ListModelInvocations(ctx, protocol.ListModelInvocationsRequest{RunID: started.RunID})
	if err != nil || len(calls.Data) != 1 {
		t.Fatalf("active Run model calls = %+v, %v", calls, err)
	}
	lookup := protocol.ListModelEndpointsRequest{ParentCallID: calls.Data[0].CallID}
	read := func() protocol.ModelEndpointInvocation {
		t.Helper()
		values, err := api.ListModelEndpoints(ctx, lookup)
		if err != nil || len(values.Data) != 1 {
			t.Fatalf("active Run did not expose one endpoint: %v", err)
		}
		return values.Data[0]
	}
	original := read()
	if original.State != protocol.ModelInvocationStarted {
		t.Fatalf("physical endpoint %s state = %s, want started", original.ID, original.State)
	}
	if err := host.application.recoverUncertainExecutions(ctx); err != nil {
		t.Fatal(err)
	}
	if after := read(); after.ID != original.ID || after.State != protocol.ModelInvocationStarted {
		t.Fatalf("startup recovery changed endpoint %s to %s in state %s: %s", original.ID, after.ID, after.State, after.Failure)
	}
	release()
	waitForRunEvents(t, finished, "the live Run to settle")
	settled := read()
	run, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil || run.Outcome == nil || run.Outcome.Type != runoutcome.Completed ||
		settled.ID != original.ID || settled.State != protocol.ModelInvocationCompleted || settled.Response == "" {
		t.Fatalf("live Run after recovery = %+v, %v, endpoint %s state = %s, response present = %t",
			run, err, settled.ID, settled.State, settled.Response != "")
	}
}

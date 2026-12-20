package bootstrap

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chatclient"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func TestWaitingGoalLocksItsOriginalWorkspace(t *testing.T) {
	observer := &admissionWaitObserver{waiting: make(chan struct{}, 1)}
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(observer))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(tracer)
	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
		if err := tracer.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})

	model := newLifecycleModel()
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	runtime := poMCPOpen(t, cfg)
	poMCPActivate(runtime, filepath.Join(firstPartyPackages, "goals"))
	ctx, stop := context.WithTimeout(protocolLifecycleContext(t.Context()), lifecycleWaitBudget(t))
	defer stop()
	session, err := runtime.api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "Move a waiting Goal"})
	if err != nil {
		t.Fatal(err)
	}
	release, acquired, err := runtime.application.admissions.AcquireWorkingTreeMutation(testWorkspace(t, runtime.api, session.WorkspaceID).Root.HostPath)
	if err != nil || !acquired {
		t.Fatalf("hold the original working tree: acquired=%t, %v", acquired, err)
	}
	defer release()
	started, err := runtime.api.StartGoal(ctx, protocol.StartGoalRequest{
		SessionID: session.ID, Objective: "Run in the Session's current workspace.",
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-observer.waiting:
	case <-ctx.Done():
		t.Fatalf("Goal did not reach the blocked working tree: %v", ctx.Err())
	}

	workspace := t.TempDir()
	updated, err := runtime.api.UpdateSession(ctx, protocol.UpdateSessionRequest{
		SessionID: session.ID, Version: session.Version,
		WorkspaceID: protocol.Set(testWorkspaceID(t, runtime.api, workspace)),
	})
	if !errors.Is(err, protocol.ErrBindingLocked) || updated != nil {
		t.Fatalf("rebound a Session that owns a waiting Goal: %+v, %v", updated, err)
	}
	persisted, err := runtime.api.GetSession(ctx, session.ID)
	if err != nil || persisted.WorkspaceID != session.WorkspaceID || persisted.Version != session.Version {
		t.Fatalf("refused rebinding changed the goal scope: %+v, %v", persisted, err)
	}
	release()
	select {
	case <-model.firstCallStarted:
	case <-ctx.Done():
		t.Fatalf("Goal stayed blocked after releasing the original workspace: %v", ctx.Err())
	}
	if err := runtime.api.StopGoal(ctx, started.GoalTarget); err != nil {
		t.Fatal(err)
	}
}

type admissionWaitObserver struct{ waiting chan struct{} }

func (o *admissionWaitObserver) OnStart(_ context.Context, span sdktrace.ReadWriteSpan) {
	if span.Name() == "wait for session admission" {
		select {
		case o.waiting <- struct{}{}:
		default:
		}
	}
}

func (*admissionWaitObserver) OnEnd(sdktrace.ReadOnlySpan)      {}
func (*admissionWaitObserver) Shutdown(context.Context) error   { return nil }
func (*admissionWaitObserver) ForceFlush(context.Context) error { return nil }

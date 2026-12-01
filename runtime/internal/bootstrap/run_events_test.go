package bootstrap

import (
	"context"
	"errors"
	"iter"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
)

func TestNativeRunObservationPreservesCancellationCause(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, api := openProtocolRuntime(t, newLifecycleModel())
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	deadline, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	ctx, cancel := context.WithCancelCause(deadline)
	defer cancel(nil)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	opening := host.Endpoint().Invoke(ctx, delivery.RunsStart, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "hold while the observer detaches"}},
	}, protocol.CallMetadata{IdempotencyKey: "detach-original-run-observer"})
	started, events, err := opening.Stream[*protocol.StartRunResponse, protocol.RunEvent](delivery.RunsStart.String())
	if err != nil {
		t.Fatal(err)
	}
	detached := errors.New("run observer detached")
	var observationErr error
	for event, err := range events {
		if err != nil {
			observationErr = err
			break
		}
		if context.Cause(ctx) == detached {
			t.Errorf("detached observer received %s", event.Event.Type)
		}
		cancel(detached)
	}
	if !errors.Is(observationErr, context.Canceled) || !errors.Is(observationErr, detached) || errors.Is(observationErr, protocol.ErrInternalError) {
		t.Fatalf("run observation returned %v", observationErr)
	}
	run, err := api.GetRun(deadline, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil || run.Status != protocol.RunStatusRunning {
		t.Fatalf("run after detaching = %+v, %v", run, err)
	}
}

type runEventCollection struct {
	events []protocol.RunEvent
	err    error
}

func collectRunEvents(events iter.Seq2[protocol.RunEvent, error]) <-chan runEventCollection {
	done := make(chan runEventCollection, 1)
	go func() {
		defer close(done)
		var result runEventCollection
		for event, err := range events {
			if err != nil {
				result.err = err
				break
			}
			result.events = append(result.events, event)
		}
		done <- result
	}()
	return done
}

func waitForRunEvents(t *testing.T, done <-chan runEventCollection, phase string) []protocol.RunEvent {
	t.Helper()
	select {
	case result := <-done:
		if result.err != nil {
			t.Fatalf("%s event stream failed: %v", phase, result.err)
		}
		if len(result.events) == 0 {
			t.Fatalf("%s emitted no run events", phase)
		}
		return result.events
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatalf("timed out waiting for %s events", phase)
		return nil
	}
}

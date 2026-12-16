package bootstrap

import (
	"context"
	"errors"
	"iter"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func awaitRuntimeState[T any](t *testing.T, parent context.Context, api *delivery.Handler, topic protocol.RuntimeTopic, target string, read func(context.Context) (T, error), ready func(T) bool) T {
	t.Helper()
	ctx, cancel := context.WithTimeout(parent, lifecycleWaitBudget(t))
	defer cancel()
	_, changes, err := api.SubscribeRuntime(ctx, protocol.RuntimeSubscribeRequest{Topics: []protocol.RuntimeTopic{topic}})
	if err != nil {
		t.Fatal(err)
	}
	next, stop := iter.Pull2(changes)
	defer stop()
	for {
		current, err := read(ctx)
		if err != nil {
			t.Fatalf("read %s: %v", target, err)
		}
		if ready(current) {
			return current
		}
		if _, err, ok := next(); err != nil || !ok {
			t.Fatalf("%s observation for %s ended at %+v: %v", topic, target, current, errors.Join(err, context.Cause(ctx)))
		}
	}
}

func waitForProtocolRunTerminal(t *testing.T, ctx context.Context, api *delivery.Handler, runID string) *protocol.RunRef {
	t.Helper()
	return awaitRuntimeState(t, ctx, api, protocol.TopicRunsChanged, "Run "+runID, func(ctx context.Context) (*protocol.RunRef, error) {
		return api.GetRun(ctx, protocol.GetRunRequest{RunID: runID})
	}, func(run *protocol.RunRef) bool {
		return run.Status == protocol.RunStatusFinished
	})
}

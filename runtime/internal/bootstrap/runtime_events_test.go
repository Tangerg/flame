package bootstrap

import (
	"context"
	"errors"
	"iter"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func awaitRuntimeState[T any](t *testing.T, parent context.Context, api *protocolFixture, topic protocol.Topic, target string, read func(context.Context) (T, error), ready func(T) bool) T {
	t.Helper()
	ctx, cancel := context.WithTimeout(parent, lifecycleWaitBudget(t))
	defer cancel()
	_, changes, err := api.subscribe[*protocol.CatalogStart, protocol.CatalogEvent](ctx, "runtime.watch", protocol.WatchRuntimeRequest{Topics: []protocol.Topic{topic}})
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
			t.Fatalf("%s observation for %s ended at %+v: %v", topic.Name, target, current, errors.Join(err, context.Cause(ctx)))
		}
	}
}

func getRunRequest(t *testing.T, api *protocolFixture, id string) protocol.GetRunRequest {
	t.Helper()
	req, found := findRun(t, func(ctx context.Context, request protocol.ListRunsRequest) (*protocol.Page[protocol.Run], error) {
		return api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", request)
	}, id)
	if !found {
		t.Fatalf("missing run %s in catalog", id)
	}
	return req
}

func findRun(t *testing.T, list func(context.Context, protocol.ListRunsRequest) (*protocol.Page[protocol.Run], error), id string) (protocol.GetRunRequest, bool) {
	t.Helper()
	ctx := t.Context()
	query := protocol.ListRunsRequest{IncludeChildren: true}
	for {
		page, err := list(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		for _, work := range page.Data {
			if work.ID == id {
				return protocol.GetRunRequest{SessionKey: work.Key(), RunID: id}, true
			}
		}
		if page.NextCursor == "" {
			return protocol.GetRunRequest{}, false
		}
		query.Cursor = page.NextCursor
	}
}

func waitForProtocolRunTerminal(t *testing.T, ctx context.Context, api *protocolFixture, runID string) *protocol.RunDetail {
	t.Helper()
	request := getRunRequest(t, api, runID)
	return awaitRuntimeState(t, ctx, api, protocol.Topic{Name: protocol.TopicRuns}, "Run "+runID, func(ctx context.Context) (*protocol.RunDetail, error) {
		return api.query[*protocol.RunDetail](ctx, "runs.get", request)
	}, func(run *protocol.RunDetail) bool {
		return run.Run.Status == protocol.RunStatusFinished
	})
}

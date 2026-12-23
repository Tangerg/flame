package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestCatalogBurstPreservesScopedRecoveryAndPrioritizesWithdrawal(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	r.poMCPTools(new(installedServerKey(installed.ID, "schedules")), scheduleToolsReady)
	source := installed.source("schedules-provider")
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, fixtureCommandKey("burst-session")).(*protocol.SessionInfo).Session
	topic := protocol.Topic{Name: protocol.TopicSessions, SessionID: session.ID}
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	watch := func(other protocol.Topic) iter.Seq2[protocol.CatalogEvent, error] {
		t.Helper()
		_, events, err := r.api.subscribe[*protocol.CatalogStart, protocol.CatalogEvent](ctx, "runtime.watch", protocol.WatchRuntimeRequest{
			Topics: []protocol.Topic{topic, other},
		})
		if err != nil {
			t.Fatal(err)
		}
		return events
	}
	surviving := watch(protocol.Topic{Name: protocol.TopicModels})
	withdrawn := watch(protocol.Topic{Name: protocol.TopicContribution, Source: &source})
	// Neither reader drains until the burst and the withdrawal have committed.
	for i := range 128 {
		updated, err := r.api.command[*protocol.Session](ctx, "sessions.update", protocol.UpdateSessionRequest{
			SessionID: session.ID, Version: session.Version, Title: new(fmt.Sprintf("burst %d", i)),
		})
		if err != nil {
			t.Fatal(err)
		}
		session = *updated
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("burst-withdraw"))
	next, stop := iter.Pull2(withdrawn)
	defer stop()
	if event, err, ok := next(); !ok || !errors.Is(err, protocol.ErrForbidden) || event != (protocol.CatalogEvent{}) {
		t.Fatalf("queued data took precedence over withdrawal: %+v, %v, %v", event, err, context.Cause(ctx))
	}
	for event, err := range surviving {
		if err != nil {
			t.Fatal(err)
		}
		if event.Resync == nil {
			continue
		}
		if event.Resync.Reason != protocol.ResyncOverload || !reflect.DeepEqual(event.Resync.Topics, []protocol.Topic{topic}) {
			t.Fatalf("overload broadened the affected scopes: %+v", event.Resync)
		}
		current := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: session.ID}, "").(*protocol.SessionInfo)
		if current.Session != session {
			t.Fatalf("rebuilding after overload returned %+v, want %+v", current.Session, session)
		}
		return
	}
	t.Fatalf("catalog did not signal overload after the last commit: %v", context.Cause(ctx))
}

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

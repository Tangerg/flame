package bootstrap

import (
	"context"
	"database/sql/driver"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chatclient"
	modernsqlite "modernc.org/sqlite"
)

func TestGoalPausesWhenCommittedResourceRetirementFails(t *testing.T) {
	var attempts atomic.Int32
	if err := modernsqlite.RegisterScalarFunction("test_count_goal_retirement", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			attempts.Add(1)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	model := newLifecycleModel()
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	runtime := poMCPOpen(t, cfg)
	poMCPActivate(runtime, filepath.Join(firstPartyPackages, "goals"))
	ctx, stop := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer stop()
	session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Session with committed cleanup"}})
	if err != nil {
		t.Fatal(err)
	}
	archive, err := runtime.api.exportArchive(ctx, session.ID)
	if err != nil || archive == nil {
		t.Fatalf("export Session before replacement: %v", err)
	}
	questionCrashDatabase(t, cfg.stores.DataDirectory, `CREATE TRIGGER refuse_goal_retirement_completion
		BEFORE DELETE ON committed_session_resource_retirements
		BEGIN
			SELECT test_count_goal_retirement();
			SELECT RAISE(ABORT, 'test refused retirement completion');
		END`)
	if _, err := restoreArchive(ctx, runtime.Endpoint(), *archive); err != nil {
		t.Fatalf("committed replacement failed: %v", err)
	}
	if _, err := runtime.api.query[*protocol.GoalSlot](ctx, "goals.get", session.Key()); !errors.Is(err, protocol.ErrHistoryChanged) {
		t.Fatalf("read old history: %v", err)
	}
	session, err = runtime.api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	id := testsupport.MustSessionID(session.ID)
	original, pending, err := cfg.stores.ResourceRetirements.Lookup(ctx, id)
	if err != nil || !pending || attempts.Swap(0) != 1 {
		t.Fatalf("original cleanup did not leave a retirement: pending=%t, %v", pending, err)
	}
	_, changes, err := runtime.api.subscribe[*protocol.CatalogStart, protocol.CatalogEvent](ctx, "runtime.watch", protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicGoals}}})
	if err != nil {
		t.Fatal(err)
	}
	started, err := runtime.api.command[*protocol.Goal](ctx, "goals.start", protocol.StartGoalRequest{
		SessionKey: session.Key(), SlotVersion: emptyGoalSlot(t, runtime.api, session.Key()).Version, Objective: "Continue after cleanup is available.",
	})
	if err != nil {
		t.Fatal(err)
	}
	var goal *protocol.Goal
	for _, err := range changes {
		if err != nil {
			t.Fatal(err)
		}
		slot, err := runtime.api.query[*protocol.GoalSlot](ctx, "goals.get", session.Key())
		if err != nil {
			t.Fatal(err)
		}
		goal = slot.Current
		if err != nil || goal == nil {
			t.Fatalf("read Goal after failed admission: %+v, %v", goal, err)
		}
		if goal.Status != protocol.GoalActive {
			break
		}
	}
	if goal == nil || goal.Status != protocol.GoalPaused || goal.Reason == nil || goal.Reason.Code != goalworkflow.GoalReasonRunStartFailed {
		t.Fatalf("Goal did not pause for the failed admission: %+v, %v", goal, ctx.Err())
	}
	current, pending, err := cfg.stores.ResourceRetirements.Lookup(ctx, id)
	if err != nil || !pending || current != original || attempts.Load() != 1 {
		t.Fatalf("failed admission changed the original retirement: attempts=%d, pending=%t, %v", attempts.Load(), pending, err)
	}
	page, err := runtime.api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID})
	if err != nil || len(page.Data) != 0 {
		t.Fatalf("failed admission opened a Run: %+v, %v", page, err)
	}

	questionCrashDatabase(t, cfg.stores.DataDirectory, `DROP TRIGGER refuse_goal_retirement_completion`)
	if goal.GoalID != started.GoalID {
		t.Fatal("changed goal identity")
	}
	resumed, err := runtime.api.command[*protocol.Goal](ctx, "goals.resume", goal.GoalTarget)
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, model.firstCallStarted, "the resumed Goal's original retirement to settle before dispatch")
	if _, pending, err := cfg.stores.ResourceRetirements.Lookup(ctx, id); err != nil || pending {
		t.Fatalf("resumed Goal crossed a pending retirement: pending=%t, %v", pending, err)
	}
	if _, err := runtime.api.command[*protocol.Goal](ctx, "goals.stop", resumed.GoalTarget); err != nil {
		t.Fatal(err)
	}
}

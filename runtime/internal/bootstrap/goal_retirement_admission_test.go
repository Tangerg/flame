package bootstrap

import (
	"context"
	"database/sql/driver"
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
	ctx, stop := context.WithTimeout(protocolLifecycleContext(t.Context()), lifecycleWaitBudget(t))
	defer stop()
	session, err := runtime.api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "Session with committed cleanup"})
	if err != nil {
		t.Fatal(err)
	}
	archive, err := runtime.api.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: session.ID})
	if err != nil || archive.Artifact == nil {
		t.Fatalf("export Session before replacement: %v", err)
	}
	questionCrashDatabase(t, cfg.stores.DataDirectory, `CREATE TRIGGER refuse_goal_retirement_completion
		BEFORE DELETE ON committed_session_resource_retirements
		BEGIN
			SELECT test_count_goal_retirement();
			SELECT RAISE(ABORT, 'test refused retirement completion');
		END`)
	if _, err := callSessionImport(ctx, runtime.Endpoint(), *archive.Artifact); err != nil {
		t.Fatalf("committed replacement failed: %v", err)
	}
	id := testsupport.MustSessionID(session.ID)
	original, pending, err := cfg.stores.ResourceRetirements.Lookup(ctx, id)
	if err != nil || !pending || attempts.Swap(0) != 1 {
		t.Fatalf("original cleanup did not leave a retirement: pending=%t, %v", pending, err)
	}
	_, changes, err := runtime.api.SubscribeRuntime(ctx, protocol.RuntimeSubscribeRequest{Topics: []protocol.RuntimeTopic{protocol.TopicGoalsChanged}})
	if err != nil {
		t.Fatal(err)
	}
	started, err := runtime.api.StartGoal(ctx, protocol.StartGoalRequest{
		SessionID: session.ID, Objective: "Continue after cleanup is available.",
	})
	if err != nil {
		t.Fatal(err)
	}
	var goal *protocol.Goal
	for _, err := range changes {
		if err != nil {
			t.Fatal(err)
		}
		goal, err = runtime.api.GetGoal(ctx, protocol.GetGoalRequest{SessionID: session.ID})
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
	page, err := runtime.api.ListRuns(ctx, protocol.ListRunsRequest{SessionID: session.ID})
	if err != nil || len(page.Data) != 0 {
		t.Fatalf("failed admission opened a Run: %+v, %v", page, err)
	}

	questionCrashDatabase(t, cfg.stores.DataDirectory, `DROP TRIGGER refuse_goal_retirement_completion`)
	if _, err := runtime.api.ResumeGoal(ctx, started.GoalTarget); err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, model.firstCallStarted, "the resumed Goal's original retirement to settle before dispatch")
	if _, pending, err := cfg.stores.ResourceRetirements.Lookup(ctx, id); err != nil || pending {
		t.Fatalf("resumed Goal crossed a pending retirement: pending=%t, %v", pending, err)
	}
	if err := runtime.api.StopGoal(ctx, started.GoalTarget); err != nil {
		t.Fatal(err)
	}
}

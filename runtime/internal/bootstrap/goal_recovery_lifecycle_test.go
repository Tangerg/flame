package bootstrap

import (
	"database/sql/driver"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginservices"
	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	modernsqlite "modernc.org/sqlite"
)

func TestGoalRecoversUnsettledRunBoundary(t *testing.T) {
	attempted := make(chan struct{}, 1)
	if err := modernsqlite.RegisterScalarFunction("test_goal_pause_attempted", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			select {
			case attempted <- struct{}{}:
			default:
			}
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	t.Run("waiting", func(t *testing.T) {
		before, after := recoverUnsettledGoal(t, attempted, false)
		if after.Info.Current.Goal.Reason.Code != goalworkflow.GoalReasonAwaitingInput || after.Info.Current.Goal.Used.Runs != "0" {
			t.Fatalf("Goal after restart = %s, usage %+v; want awaiting input without charging a Run", after.Info.Current.Goal.Reason.Code, after.Info.Current.Goal.Used)
		}
		if after.Info.Current.Active.Status != protocol.RunStatusWaiting ||
			len(after.Requests.Data) != 1 ||
			after.Requests.Data[0].ItemID != before.Requests.Data[0].ItemID {
			t.Fatalf("Run after restart = %+v, interrupts = %+v; want the same committed question", after.Info.Current.Active, after.Requests.Data)
		}
	})
	t.Run("canceled", func(t *testing.T) {
		_, after := recoverUnsettledGoal(t, attempted, true)
		if after.Info.Current.Goal.Reason.Code != goalworkflow.GoalReasonRunNotCompleted ||
			after.Info.Current.Goal.Reason.RunOutcome != runoutcome.Canceled || after.Info.Current.Goal.Used.Runs != "1" {
			t.Fatalf("Goal after restart = %+v, usage %+v; want the canceled Run charged once", after.Info.Current.Goal.Reason, after.Info.Current.Goal.Used)
		}
		if after.Info.Current.Latest.Outcome == nil || after.Info.Current.Latest.Outcome.Kind != runoutcome.Canceled || len(after.Requests.Data) != 0 {
			t.Fatalf("Run after restart = %+v, interrupts = %+v; want the canceled Run and no open question", after.Info.Current.Latest, after.Requests.Data)
		}
	})
}

func recoverUnsettledGoal(t *testing.T, attempted <-chan struct{}, cancelWaiting bool) (*protocol.SessionView, *protocol.SessionView) {
	t.Helper()
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	model := newLifecycleModel()
	host, api, _ := openProtocolRuntime(t, model)
	original := &poMCPRuntime{t: t, Instance: host, api: api}
	poMCPActivate(original, filepath.Join(firstPartyPackages, "goals"))
	questionCrashDatabase(t, home, `CREATE TRIGGER refuse_goal_pause BEFORE UPDATE OF status ON goals
		BEGIN
			SELECT test_goal_pause_attempted();
			SELECT RAISE(ABORT, 'test interrupted Goal pause');
		END`)
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, t.TempDir()),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := api.command[*protocol.Goal](ctx, "goals.start", protocol.StartGoalRequest{
		SessionKey: session.Key(), SlotVersion: emptyGoalSlot(t, api, session.Key()).Version, Objective: "Ask before proceeding.",
	}); err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, model.firstCallStarted, "the Goal model call")
	close(model.releaseFirstCall)
	waitForSignal(t, attempted, "the original Goal pause attempt")
	request := protocol.GetSessionSnapshotRequest{SessionID: session.ID}
	before, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", request)
	if err != nil || before.Info.Current.Goal == nil || before.Info.Current.Goal.Status != protocol.GoalActive ||
		before.Info.Current.Active == nil || before.Info.Current.Active.Status != protocol.RunStatusWaiting ||
		len(before.Requests.Data) != 1 {
		t.Fatalf("Session before restart = %+v, %v; want an active Goal with a committed question", before, err)
	}
	if cancelWaiting {
		if _, err := api.command[*protocol.Cancellation](ctx, "runs.cancel", cancelRequest(t, api, before.Info.Current.Active.ID, "the question is no longer needed")); err != nil {
			t.Fatal(err)
		}
	}
	original.close()
	questionCrashDatabase(t, home, `DROP TRIGGER refuse_goal_pause`)

	_, recovered, _ := openProtocolRuntime(t, newReplyStub("resume the original question"))
	after, err := recovered.query[*protocol.SessionView](ctx, "sessions.snapshot", request)
	if err != nil {
		t.Fatal(err)
	}
	recoveredRun := after.Info.Current.Active
	if cancelWaiting {
		recoveredRun = after.Info.Current.Latest
	}
	if after.Info.Current.Goal == nil || after.Info.Current.Goal.Status != protocol.GoalPaused || after.Info.Current.Goal.Reason == nil ||
		recoveredRun == nil || recoveredRun.ID != before.Info.Current.Active.ID {
		t.Fatalf("Session after restart = %+v, %v; want the original Run and a paused Goal", after, err)
	}
	return before, after
}

func TestGoalOwnedRunLostOnRestartIsChargedOnceAndHandedBackToTheUser(t *testing.T) {
	cfg := testRuntimeConfig(t)
	ctx := t.Context()
	const (
		sessionID     = "ses_goal_lost"
		runID         = "run_goal_lost"
		incarnationID = "incarnation_goal_lost"
	)
	createdAt := time.Date(2026, 9, 2, 9, 0, 0, 0, time.UTC)
	producer, selection := openRuntimeWithActiveGoal(t, cfg, sessionID, incarnationID, createdAt)

	if admitErr := cfg.stores.Runs.Admit(ctx, run.Draft{
		RunID: testsupport.MustRunID(runID), SessionID: testsupport.MustSessionID(sessionID), SegmentID: testsupport.MustSegmentID("seg_goal_lost"),
		ModelSelection: selection, GoalRevision: 1, GoalIncarnationID: testsupport.MustIncarnation(incarnationID), CreatedAt: createdAt,
	}); admitErr != nil {
		t.Fatalf("admit Goal-owned Run: %v", admitErr)
	}

	host := reopenPluginRuntime(t, producer, &cfg).Instance

	if err := host.application.recoverUncertainExecutions(ctx); err != nil {
		t.Fatalf("recover uncertain executions: %v", err)
	}

	storedRuns, err := cfg.stores.Runs.ListRuns(ctx, testsupport.MustSessionID(sessionID))
	if err != nil || len(storedRuns) != 1 {
		t.Fatalf("runs after recovery = (%+v, %v), want one", storedRuns, err)
	}
	if _, lost := storedRuns[0].Loss(); !storedRuns[0].State().IsTerminal() || !lost {
		ending, _ := storedRuns[0].Ending()
		t.Fatalf("recovered Run %q is %s with ending %+v, want a run_lost terminal", storedRuns[0].ID(), storedRuns[0].State(), ending)
	}

	recovered, exists, err := readBootstrapGoal(ctx, cfg.stores.Goals, sessionID)
	if err != nil || !exists {
		t.Fatalf("Goal after recovery = (%t, %v), want the Goal to survive its Run", exists, err)
	}
	if recovered.Used().Runs != 1 {
		t.Fatalf("Goal usage after recovery = %+v, want the lost Run charged once", recovered.Used())
	}
	if recovered.Status() != goal.StatusPaused ||
		recovered.Reason().Code() != goalworkflow.GoalReasonRunNotCompleted ||
		!lostRunReason(recovered.Reason()) {
		t.Fatalf("Goal after recovery = %s/%+v, want paused/runNotCompleted naming the lost outcome",
			recovered.Status(), recovered.Reason())
	}

	if closeErr := host.Close(); closeErr != nil {
		t.Fatalf("close first Runtime: %v", closeErr)
	}
	reopenTestStores(t, &cfg)
	secondHost, err := assemble(ctx, cfg, newRuntimeLifetime(t.Context(), cfg.resources), buildToolEnvironment)
	if err != nil {
		t.Fatalf("second assemble: %v", err)
	}
	t.Cleanup(func() { _ = secondHost.Close() })

	if err := secondHost.application.recoverUncertainExecutions(ctx); err != nil {
		t.Fatalf("recover uncertain executions: %v", err)
	}

	rebooted, exists, err := readBootstrapGoal(ctx, cfg.stores.Goals, sessionID)
	if err != nil || !exists {
		t.Fatalf("Goal after second boot = (%t, %v)", exists, err)
	}
	if rebooted.Used().Runs != 1 {
		t.Fatalf("Goal usage after second boot = %+v, want the same single charge", rebooted.Used())
	}
	if rebooted.Status() != goal.StatusPaused ||
		rebooted.Reason().Code() != goalworkflow.GoalReasonRunNotCompleted {
		t.Fatalf("Goal after second boot = %s/%s, want the paused Goal left alone",
			rebooted.Status(), rebooted.Reason().Code())
	}

	if admitErr := cfg.stores.Runs.Admit(ctx, run.Draft{
		RunID: testsupport.MustRunID("run_after_recovery"), SessionID: testsupport.MustSessionID(sessionID), SegmentID: testsupport.MustSegmentID("seg_after_recovery"),
		ModelSelection: selection, CreatedAt: createdAt.Add(time.Hour),
	}); admitErr != nil {
		t.Fatalf("admit after recovery = %v, want the Session slot freed", admitErr)
	}
}

func TestActiveGoalWithNoRunInFlightPausesAsInterrupted(t *testing.T) {
	cfg := testRuntimeConfig(t)
	ctx := t.Context()
	const (
		sessionID     = "ses_goal_idle"
		incarnationID = "incarnation_goal_idle"
	)
	createdAt := time.Date(2026, 9, 2, 10, 0, 0, 0, time.UTC)
	producer, _ := openRuntimeWithActiveGoal(t, cfg, sessionID, incarnationID, createdAt)
	host := reopenPluginRuntime(t, producer, &cfg).Instance

	if err := host.application.recoverUncertainExecutions(ctx); err != nil {
		t.Fatalf("recover uncertain executions: %v", err)
	}

	recovered, exists, err := readBootstrapGoal(ctx, cfg.stores.Goals, sessionID)
	if err != nil || !exists {
		t.Fatalf("Goal after restart = (%t, %v), want the Goal to survive", exists, err)
	}
	if recovered.Used().Runs != 0 {
		t.Fatalf("Goal usage after restart = %+v, want nothing charged", recovered.Used())
	}
	if recovered.Status() != goal.StatusPaused ||
		recovered.Reason().Code() != goalworkflow.GoalReasonPursuitInterrupted {
		t.Fatalf("Goal after restart = %s/%s, want paused/pursuitInterrupted",
			recovered.Status(), recovered.Reason().Code())
	}
}

func openRuntimeWithActiveGoal(t *testing.T, cfg assemblyConfig, sessionID, incarnationID string, createdAt time.Time) (*poMCPRuntime, flamemodel.Selection) {
	t.Helper()
	ctx := t.Context()
	sid := testsupport.MustSessionID(sessionID)
	selection, err := flamemodel.New("anthropic", "claude-test")
	if err != nil {
		t.Fatal(err)
	}
	owner := testsupport.Must(session.New(session.Draft{
		ID: sid, Workspace: testsupport.Must((workspaceadapter.Resolver{}).Bind(t.TempDir())),
		Selection: selection, CreatedAt: createdAt,
	}))
	if insertErr := cfg.stores.Sessions.Insert(ctx, owner); insertErr != nil {
		t.Fatalf("insert Session: %v", insertErr)
	}
	producer := poMCPOpen(t, cfg)
	poMCPActivate(producer, filepath.Join(firstPartyPackages, "goals"))
	calls := producer.application.delivery.PluginCalls.(*pluginservices.CommandCalls)
	author, _, err := calls.GoalAuthor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := calls.DecideGoal(ctx, author, goalworkflow.Request{Signal: goalworkflow.Start, Objective: "drive until done"})
	if err != nil || decision.Next == nil {
		t.Fatalf("original author did not issue the objective: %v", err)
	}
	active, err := (goal.Snapshot{Author: author, SessionID: sid, CreatedAt: createdAt, ModelSelection: selection}).Publish(*decision.Next, testsupport.MustIncarnation(incarnationID), createdAt)
	if err != nil {
		t.Fatal(err)
	}
	unwritten, err := goal.Unwritten(sid)
	if err != nil {
		t.Fatal(err)
	}
	opening, err := goal.NewReplacement(unwritten.Version(), active)
	if err != nil {
		t.Fatal(err)
	}
	if applied, saveErr := cfg.stores.Goals.Save(ctx, opening); saveErr != nil || !applied {
		t.Fatalf("save opening Goal = (%t, %v)", applied, saveErr)
	}
	return producer, selection
}

func lostRunReason(reason goal.Reason) bool {
	outcome, ok := reason.RunOutcome()
	return ok && outcome == runoutcome.Lost
}

package bootstrap

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

func TestGoalCommandsSettleTheDriveAfterCommit(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	workspace := t.TempDir()
	originalCall, replacementCall := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("Goal history"), nil
		}
		attempt := calls.Add(1)
		switch attempt {
		case 1:
			close(originalCall)
		case 2:
			close(replacementCall)
		}
		// The provider has already executed the call when the cancellation arrives.
		<-ctx.Done()
		message := chat.NewAssistantMessage(chat.NewTextPart("A late provider response."))
		return chat.NewResponse(&message, chat.FinishReasonStop, &chat.ResponseMetadata{
			Model: "claude-test", Usage: &chat.Usage{InputTokens: 10 * int64(attempt), OutputTokens: 1},
		})
	})}
	host, api, _ := openProtocolRuntime(t, model)
	runtime := &poMCPRuntime{t: t, Instance: host, api: api}
	author := poMCPActivate(runtime, filepath.Join(firstPartyPackages, "goals"))
	requireDisconnectedBackend(t, runtime, author.ID)
	ctx := t.Context()

	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, workspace), Title: "running Goal",
	}})
	if err != nil {
		t.Fatal(err)
	}
	request := session.Key()
	initial := emptyGoalSlot(t, api, request)
	invoke := func(method delivery.Name, params any, key string) protocol.OperationResult {
		return runtime.Endpoint().Invoke(ctx, method, params, protocol.CommandOptions{IdempotencyKey: key})
	}
	withRefusedReceipt := func(call func() protocol.OperationResult) {
		t.Helper()
		allowReceipt := refuseCommandReceipt(t, home)
		defer allowReceipt()
		if result := call(); result.Failure == nil {
			t.Fatal("Goal command succeeded despite a refused receipt")
		}
	}
	const original = "Keep working on the original objective."
	start := func() protocol.OperationResult {
		return invoke("goals.start", protocol.StartGoalRequest{SessionKey: request, SlotVersion: initial.Version, Objective: original}, fixtureCommandKey("start-objective"))
	}
	assertNoGoal := func() {
		t.Helper()
		current, err := api.query[*protocol.GoalSlot](ctx, "goals.get", request)
		if err != nil || current.Current != nil {
			t.Fatalf("current Goal = %+v, %v, want none", current, err)
		}
	}
	withRefusedReceipt(start)
	assertNoGoal()
	startResult := start()
	started, ok := startResult.Value.(*protocol.Goal)
	if startResult.Failure != nil || !ok || started.Status != protocol.GoalActive {
		t.Fatalf("start Goal = %+v, %v", started, startResult.Failure)
	}
	waitForSignal(t, originalCall, "original Goal Model call")
	waitCallContributorState(t, runtime, author.ID, protocol.MCPServerReady)
	runs, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID})
	if err != nil || len(runs.Data) != 1 {
		t.Fatalf("list Runs = %+v, %v, want the original Goal Run", runs, err)
	}
	originalRunID := runs.Data[0].ID

	update := func(objective, key string) protocol.OperationResult {
		return invoke("goals.revise", protocol.ReviseGoalRequest{
			GoalTarget: started.GoalTarget, Objective: objective,
		}, key)
	}
	assertOriginalDrive := func() {
		t.Helper()
		currentRun, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, originalRunID))
		if err != nil || currentRun.Run.Status != protocol.RunStatusRunning {
			t.Fatalf("original Run = %+v, %v, want running", currentRun, err)
		}
		current, err := api.query[*protocol.GoalSlot](ctx, "goals.get", request)
		if err != nil || current.Current == nil || current.Current.Status != protocol.GoalActive || current.Current.Objective != original {
			t.Fatalf("original Goal = %+v, %v, want original active objective", current, err)
		}
	}
	if refusal := update("\u2003", fixtureCommandKey("invalid-objective")).Failure; !errors.Is(refusal, protocol.ErrInvalidParams) {
		t.Fatalf("blank objective = %v, want invalid_params", refusal)
	}
	assertOriginalDrive()

	runtime.must(delivery.PluginsSetEnablement, runtime.enablement(author.ID, false), fixtureCommandKey("withdraw-author"))
	if _, err := api.command[*protocol.Goal](ctx, "goals.stop", started.GoalTarget); !errors.Is(err, protocol.ErrPluginUnavailable) {
		t.Fatalf("stop with unavailable author = %v, want plugin_unavailable", err)
	}
	assertOriginalDrive()
	runtime.must(delivery.PluginsSetEnablement, runtime.enablement(author.ID, true), fixtureCommandKey("restore-author"))

	const edited = "Continue on the replacement objective."
	edit := func() protocol.OperationResult { return update(edited, fixtureCommandKey("edit-objective")) }
	withRefusedReceipt(edit)
	assertOriginalDrive()
	result := edit()
	changed, ok := result.Value.(*protocol.Goal)
	if result.Failure != nil || !ok || changed.Status != protocol.GoalActive || changed.Objective != edited || changed.Used.Runs != 0 || changed.GoalID == started.GoalID {
		t.Fatalf("edit Goal = %+v, %v, want active replacement with no prior Runs", changed, result.Failure)
	}
	waitForSignal(t, replacementCall, "replacement Goal Model call")
	currentRun, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, originalRunID))
	if err != nil || currentRun.Run.Status != protocol.RunStatusFinished || currentRun.LocalCallsUsed != 1 || !usedInput(currentRun.Usage, 1, "10") {
		t.Fatalf("original Run when replacement starts = %+v, %v, want finished", currentRun, err)
	}
	stop := func() protocol.OperationResult {
		return invoke("goals.stop", changed.GoalTarget, fixtureCommandKey("stop-objective"))
	}
	withRefusedReceipt(stop)
	standing, err := api.query[*protocol.GoalSlot](ctx, "goals.get", request)
	if err != nil || standing.Current == nil || standing.Current.Status != protocol.GoalActive || standing.Current.Used.Runs != 0 {
		t.Fatalf("Goal after refused Stop receipt = %+v, %v, want the replacement running", standing, err)
	}
	if result := stop(); result.Failure != nil || result.Value.(*protocol.Goal).Status != protocol.GoalPaused {
		t.Fatalf("stop acknowledgement = %+v, %v", result.Value, result.Failure)
	}
	assertPaused := func() {
		t.Helper()
		current, err := api.query[*protocol.GoalSlot](ctx, "goals.get", request)
		if err != nil || current.Current == nil || current.Current.Status != protocol.GoalPaused || current.Current.Objective != edited ||
			!usedInput(current.Current.Used.UsageSummary, 1, "20") ||
			current.Current.Reason == nil || current.Current.Reason.Code != goalworkflow.GoalReasonStoppedByUser || current.Current.Used.Runs != 1 {
			t.Fatalf("settled Goal = %+v, %v, want paused replacement with exactly one Run", current, err)
		}
	}
	pausedSlot, err := api.query[*protocol.GoalSlot](ctx, "goals.get", request)
	if err != nil || pausedSlot.Current == nil || pausedSlot.Last == nil || pausedSlot.Last.Cause != protocol.GoalEndRevised || pausedSlot.Last.GoalID != started.GoalID || pausedSlot.Last.Used.Runs != 1 || !usedInput(pausedSlot.Last.Used.UsageSummary, 1, "10") {
		t.Fatalf("settled former generation: %+v, %v", pausedSlot, err)
	}
	pausedTarget := pausedSlot.Current.GoalTarget
	if _, err := api.command[*protocol.GoalSlot](ctx, "goals.clear", changed.GoalTarget); !errors.Is(err, protocol.ErrGoalStale) {
		t.Fatalf("clear stale decision: %v", err)
	}
	clear := func() protocol.OperationResult {
		return invoke("goals.clear", pausedTarget, fixtureCommandKey("clear-objective"))
	}
	resume := func() protocol.OperationResult {
		return invoke("goals.resume", pausedTarget, fixtureCommandKey("resume-objective"))
	}
	assertPaused()
	withRefusedReceipt(clear)
	assertPaused()
	withRefusedReceipt(resume)
	assertPaused()
	resumeResult := resume()
	resumed, ok := resumeResult.Value.(*protocol.Goal)
	if resumeResult.Failure != nil || !ok || resumed.Status != protocol.GoalActive || resumed.Used.Runs != 1 || !usedInput(resumed.Used.UsageSummary, 1, "20") || resumed.GoalID != changed.GoalID || resumed.Version == pausedTarget.Version {
		t.Fatalf("resume Goal = %+v, %v, want active replacement with one settled Run", resumed, resumeResult.Failure)
	}
	if result := stop(); result.Failure != nil || result.Value.(*protocol.Goal).Status != protocol.GoalPaused {
		t.Fatalf("replayed stop acknowledgement = %+v, %v", result.Value, result.Failure)
	}
	standing, err = api.query[*protocol.GoalSlot](ctx, "goals.get", request)
	if err != nil || standing.Current == nil || standing.Current.Status != protocol.GoalActive {
		t.Fatalf("replayed Stop changed the resumed Goal = %+v, %v", standing, err)
	}
	if _, err := api.command[*protocol.GoalSlot](ctx, "goals.clear", resumed.GoalTarget); !errors.Is(err, protocol.ErrGoalLocked) {
		t.Fatalf("active clear: %v", err)
	}
	paused, err := api.command[*protocol.Goal](ctx, "goals.stop", resumed.GoalTarget)
	if err != nil {
		t.Fatal(err)
	}
	cleared, err := api.command[*protocol.GoalSlot](ctx, "goals.clear", paused.GoalTarget)
	if err != nil || cleared.Current != nil || cleared.Version == initial.Version || cleared.Last == nil || cleared.Last.Cause != protocol.GoalEndCleared || cleared.Last.GoalID != resumed.GoalID {
		t.Fatalf("clear did not settle: %+v, %v", cleared, err)
	}
	if _, err := api.command[*protocol.Goal](ctx, "goals.start", protocol.StartGoalRequest{SessionKey: request, SlotVersion: initial.Version, Objective: original}); !errors.Is(err, protocol.ErrGoalStale) {
		t.Fatalf("initial empty slot reused: %v", err)
	}
	if result := edit(); result.Failure != nil {
		t.Fatal(result.Failure)
	}
	assertNoGoal()
}

func emptyGoalSlot(t *testing.T, api *protocolFixture, key protocol.SessionKey) *protocol.GoalSlot {
	t.Helper()
	slot, err := api.query[*protocol.GoalSlot](t.Context(), "goals.get", key)
	if err != nil || slot.Current != nil || slot.Version == "" {
		t.Fatalf("initial goal slot: %+v, %v", slot, err)
	}
	return slot
}

func usedInput(usage protocol.UsageSummary, calls int64, input string) bool {
	return usage.Calls == calls && usage.Tokens != nil && usage.Tokens.Input == input
}

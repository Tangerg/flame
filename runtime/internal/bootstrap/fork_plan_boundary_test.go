package bootstrap

import (
	"context"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestForkRetainsEveryCopiedRunPlanBoundary(t *testing.T) {
	const earlierStep = "inspect transient paths"
	const latestStep = "review committed state"
	const forkMethod = delivery.Name("history.fork")
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "original checkout")

	var nextPlan atomic.Pointer[string]
	var calls atomic.Int32
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		for _, tool := range request.Tools {
			if tool.Name != "set_plan" {
				continue
			}
			step := nextPlan.Swap(nil)
			if step == nil {
				break
			}
			call := chat.ToolCall{
				ID: fmt.Sprintf("plan_%d", calls.Add(1)), Name: tool.Name,
				Arguments: fmt.Sprintf(`{"steps":[{"description":%q,"status":"in_progress"}]}`, *step),
			}
			message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
			return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
		}
		return completedTextResponse("done"), nil
	})
	host, api, _ := openProtocolRuntime(t, model)
	author := poMCPActivate(&poMCPRuntime{t: t, Instance: host, api: api}, filepath.Join(firstPartyPackages, "plans"))
	ctx := t.Context()
	parent, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, source), Title: "Original Plans",
	}})
	if err != nil {
		t.Fatal(err)
	}

	start := func(step string) string {
		t.Helper()
		if step != "" {
			nextPlan.Store(&step)
		}
		result, events, err := api.startObserved(ctx, parent.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Complete this Plan turn"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitBoundary(t, events, "Plan boundary")
		waitForProtocolRunTerminal(t, ctx, api, result.RunID)
		finished, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, result.RunID))
		if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("Plan Run did not complete: %+v, %v", finished, err)
		}
		if step != "" && nextPlan.Load() != nil {
			t.Fatalf("Run %q did not call the installed Plan author", result.RunID)
		}
		return result.RunID
	}
	start("")
	start(earlierStep)
	original, err := api.exportArchive(ctx, parent.ID)
	if err != nil || original == nil || original.Plan == nil ||
		original.Plan.Author.InstallationID != author.ID {
		t.Fatalf("earlier Plan did not retain its author before the fork: %+v, %v", original, err)
	}
	firstVersion, err := api.query[*protocol.Plan](ctx, "plans.get", protocol.GetPlanRequest{SessionKey: parent.Key()})
	if err != nil || firstVersion == nil || len(firstVersion.Steps) != 1 || firstVersion.Steps[0].ID == "" {
		t.Fatalf("original step identity: %+v, %v", firstVersion, err)
	}
	latestRun := start(latestStep)
	earlier, err := api.query[*protocol.Plan](ctx, "plans.get", protocol.GetPlanRequest{SessionKey: parent.Key(), Version: firstVersion.Version})
	if err != nil || earlier == nil || earlier.PlanRef != firstVersion.PlanRef || len(earlier.Steps) != 1 || earlier.Steps[0] != firstVersion.Steps[0] {
		t.Fatalf("reading the earlier immutable version after replacement: %+v, %v", earlier, err)
	}

	expectPlan := func(sessionID, step string) {
		t.Helper()
		info, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: sessionID})
		if err != nil {
			t.Fatal(err)
		}
		current, err := api.query[*protocol.Plan](ctx, "plans.get", protocol.GetPlanRequest{SessionKey: info.Key()})
		if err != nil {
			t.Fatal(err)
		}
		if step == "" {
			if current != nil || info.Current.Plan != nil {
				t.Errorf("session %q did not restore the empty plan slot: %+v", sessionID, current)
			}
			return
		}
		if current == nil || info.Current.Plan == nil || current.PlanRef != *info.Current.Plan || len(current.Steps) != 1 || current.Steps[0].Description != step {
			t.Errorf("Session %q Plan = %+v, want %q", sessionID, current, step)
		}
	}
	expectPlan(parent.ID, latestStep)
	preview := reviewFork(t, host.Endpoint(), parent.ID, latestRun, "Copied Plans", true)
	request := protocol.Confirmation{Preview: preview.Preview}
	meta := protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("copy-historical-plans")}
	fork, err := host.Endpoint().Call[protocol.Confirmation, *protocol.Forked](ctx, forkMethod, request, meta)
	if err != nil {
		t.Fatal(err)
	}
	if fork.Session.WorkspaceID != testWorkspaceID(t, api, preview.Worktree.PlannedRoot.HostPath) {
		t.Fatalf("fork workspace = %+v, want %+v", fork.Session.WorkspaceID, preview.Worktree.PlannedRoot)
	}
	expectPlan(fork.Session.ID, latestStep)
	if _, err := api.command[*protocol.Removed](ctx, "sessions.delete", deletionRequest(t, api, parent.ID)); err != nil {
		t.Fatal(err)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, api, _ := openProtocolRuntime(t, model)
	endpoint := restarted.Endpoint()
	replayed, err := endpoint.Call[protocol.Confirmation, *protocol.Forked](ctx, forkMethod, request, meta)
	if err != nil || replayed == nil || replayed.Session.ID != fork.Session.ID {
		t.Fatalf("copied Session receipt depended on the deleted parent: %+v, %v", replayed, err)
	}
	runs, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: fork.Session.ID})
	if err != nil || len(runs.Data) != 3 {
		t.Fatalf("fork must copy all three Runs: %+v, %v", runs, err)
	}

	branch, err := endpoint.Call[protocol.Confirmation, *protocol.Forked](ctx, forkMethod,
		protocol.Confirmation{Preview: reviewFork(t, endpoint, fork.Session.ID, runs.Data[1].ID, "Earlier Plan", false).Preview},
		protocol.CommandOptions{IdempotencyKey: "branch-from-earlier-plan"})
	if err != nil {
		t.Fatal(err)
	}
	expectPlan(branch.Session.ID, earlierStep)
	copied, err := api.exportArchive(ctx, branch.Session.ID)
	if err != nil || copied == nil || copied.Plan == nil ||
		copied.Plan.Author != original.Plan.Author {
		t.Fatalf("forked Plan borrowed a different author: %+v, %v", copied, err)
	}
	if _, err := endpoint.Call[protocol.Confirmation, *protocol.RollbackResult](ctx, rollbackCrashMethod,
		reviewRollback(t, endpoint, fork.Session.ID, runs.Data[2].ID, protocol.RollbackHistory),
		protocol.CommandOptions{IdempotencyKey: "restore-recorded-empty-plan"}); err != nil {
		t.Fatal(err)
	}
	expectPlan(fork.Session.ID, "")

	for _, id := range []string{fork.Session.ID, branch.Session.ID} {
		if _, err := api.command[*protocol.Removed](ctx, "sessions.delete", deletionRequest(t, api, id)); err != nil {
			t.Fatal(err)
		}
	}
	if err := restarted.Close(); err != nil {
		t.Fatal(err)
	}
	requireNoPlanText(t, home)
}

func requireNoPlanText(t *testing.T, dataDirectory string) {
	t.Helper()
	db, err := persistencefixture.OpenRawSQL(dataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	var remaining int
	if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM plan_documents`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("deleted Sessions left %d Plan texts: %v", remaining, err)
	}
}

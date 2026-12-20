package bootstrap

import (
	"context"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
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
			return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, nil)
		}
		return completedTextResponse("done"), nil
	})
	host, api, _ := openProtocolRuntime(t, model)
	author := poMCPActivate(&poMCPRuntime{t: t, Instance: host, api: api}, filepath.Join(firstPartyPackages, "plans"))
	ctx := protocolLifecycleContext(t.Context())
	parent, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		WorkspaceID: testWorkspaceID(t, api, source), Title: "Original Plans",
	})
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
		finished, err := api.GetRun(ctx, getRunRequest(t, api, result.RunID))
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
	original, err := api.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: parent.ID})
	if err != nil || original.Artifact == nil || original.Artifact.PlanSource == nil ||
		original.Artifact.PlanSource.InstallationID != author.ID {
		t.Fatalf("earlier Plan did not retain its author before the fork: %+v, %v", original, err)
	}
	firstVersion, err := api.GetPlan(ctx, protocol.GetPlanRequest{SessionKey: parent.Key()})
	if err != nil || firstVersion == nil || len(firstVersion.Steps) != 1 || firstVersion.Steps[0].ID == "" {
		t.Fatalf("original step identity: %+v, %v", firstVersion, err)
	}
	latestRun := start(latestStep)
	earlier, err := api.GetPlan(ctx, protocol.GetPlanRequest{SessionKey: parent.Key(), Version: firstVersion.Version})
	if err != nil || earlier == nil || earlier.PlanRef != firstVersion.PlanRef || len(earlier.Steps) != 1 || earlier.Steps[0] != firstVersion.Steps[0] {
		t.Fatalf("reading the earlier immutable version after replacement: %+v, %v", earlier, err)
	}

	expectPlan := func(sessionID, step string) {
		t.Helper()
		info, err := api.GetSession(ctx, sessionID)
		if err != nil {
			t.Fatal(err)
		}
		current, err := api.GetPlan(ctx, protocol.GetPlanRequest{SessionKey: info.Key()})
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
	preview, err := api.PreviewSessionFork(ctx, protocol.PreviewSessionForkRequest{SessionID: parent.ID, FromRunID: latestRun})
	if err != nil {
		t.Fatal(err)
	}
	request := protocol.ForkSessionRequest{SessionID: parent.ID, FromRunID: latestRun, Title: "Copied Plans", Worktree: &preview.Worktree}
	meta := protocol.CallMetadata{IdempotencyKey: "copy-historical-plans"}
	fork, err := host.Endpoint().Call[protocol.ForkSessionRequest, *protocol.Session](ctx, forkMethod, request, meta)
	if err != nil {
		t.Fatal(err)
	}
	if fork.WorkspaceID != testWorkspaceID(t, api, preview.Destination.Path) {
		t.Fatalf("fork workspace = %+v, want %+v", fork.WorkspaceID, preview.Destination)
	}
	expectPlan(fork.ID, latestStep)
	if _, err := api.DeleteSession(ctx, deletionRequest(t, api, parent.ID)); err != nil {
		t.Fatal(err)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, api, _ := openProtocolRuntime(t, model)
	endpoint := restarted.Endpoint()
	replayed, err := endpoint.Call[protocol.ForkSessionRequest, *protocol.Session](ctx, forkMethod, request, meta)
	if err != nil || replayed == nil || replayed.ID != fork.ID {
		t.Fatalf("copied Session receipt depended on the deleted parent: %+v, %v", replayed, err)
	}
	runs, err := api.ListRuns(ctx, protocol.ListRunsRequest{SessionID: fork.ID})
	if err != nil || len(runs.Data) != 3 {
		t.Fatalf("fork must copy all three Runs: %+v, %v", runs, err)
	}

	branch, err := endpoint.Call[protocol.ForkSessionRequest, *protocol.Session](ctx, forkMethod,
		protocol.ForkSessionRequest{SessionID: fork.ID, FromRunID: runs.Data[1].ID, Title: "Earlier Plan"},
		protocol.CallMetadata{IdempotencyKey: "branch-from-earlier-plan"})
	if err != nil {
		t.Fatal(err)
	}
	expectPlan(branch.ID, earlierStep)
	copied, err := api.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: branch.ID})
	if err != nil || copied.Artifact == nil || copied.Artifact.PlanSource == nil ||
		*copied.Artifact.PlanSource != *original.Artifact.PlanSource {
		t.Fatalf("forked Plan borrowed a different author: %+v, %v", copied, err)
	}
	if _, err := endpoint.Call[protocol.RollbackSessionRequest, *protocol.RollbackSessionResponse](ctx, rollbackCrashMethod,
		protocol.RollbackSessionRequest{
			SessionID: fork.ID, ToRunID: runs.Data[2].ID,
			ExpectedLastRootRunID: runs.Data[0].ID, ExpectedWorkspacePath: testWorkspace(t, api, replayed.WorkspaceID).Root.HostPath,
		},
		protocol.CallMetadata{IdempotencyKey: "restore-recorded-empty-plan"}); err != nil {
		t.Fatal(err)
	}
	expectPlan(fork.ID, "")
}

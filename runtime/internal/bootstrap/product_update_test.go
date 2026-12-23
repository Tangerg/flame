package bootstrap

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

// A product update replaces the release behind every bundled plugin. Work the
// user left open and decisions already made must continue with the new release.
func TestUserWorkContinuesAcrossAProductUpdate(t *testing.T) {
	const (
		planRequest   = "Plan the upload change before editing."
		goalObjective = "Ship the upload change."
	)
	var updated atomic.Bool
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("Product update"), nil
		}
		asked := func(text string) bool {
			return slices.ContainsFunc(request.Messages, func(message chat.Message) bool {
				return message.Role == chat.RoleUser && strings.Contains(message.Text(), text)
			})
		}
		switch {
		case asked(planRequest):
			return nextScriptedCall(request, "The plan is finished.",
				chat.ToolCall{ID: "enter", Name: string(builtin.EnterPlanMode), Arguments: `{}`},
				chat.ToolCall{ID: "propose", Name: string(builtin.SetPlan), Arguments: `{"steps":[{"id":"upload","description":"Change the upload","status":"pending"}]}`},
				chat.ToolCall{ID: "review", Name: string(builtin.ExitPlanMode), Arguments: `{"revision":1}`},
				chat.ToolCall{ID: "finish", Name: string(builtin.SetPlan), Arguments: `{"steps":[{"id":"upload","description":"Change the upload","status":"completed"}]}`},
			)
		case asked(goalObjective):
			report := chat.ToolCall{ID: "blocked", Name: string(builtin.ReportGoalOutcome), Arguments: `{"outcome":"blocked","reason":"Needs the update"}`}
			if updated.Load() {
				report = chat.ToolCall{ID: "completed", Name: string(builtin.ReportGoalOutcome), Arguments: `{"outcome":"completed"}`}
			}
			return nextScriptedCall(request, "The goal reported its outcome.", report)
		}
		return completedTextResponse("Nothing to do."), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := distributionRuntime(t, `{
        "packages":{"plans":true,"goals":true},
        "providers":[
            {"package":"flame.plans","contribution":"plan-workflow"},
            {"package":"flame.goals","contribution":"goal-workflow"}
        ],
        "workspaceTools":"read-only"
    }`)
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)
	workspace := protocol.WorkspaceRequest{WorkspaceID: testWorkspaceID(t, r.api, cfg.defaultWorkspacePath)}
	create := func(title string) *protocol.SessionInfo {
		t.Helper()
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: workspace.WorkspaceID, Title: title}}, fixtureCommandKey("create-"+title)).(*protocol.SessionInfo)
	}
	planned, pursued := create("Plan"), create("Goal")

	planRun := r.runText(planned.ID, planRequest, fixtureCommandKey("plan"))
	r.pendingRequest(planRun, protocol.RequestPlanReview)

	started, err := r.api.command[*protocol.Goal](t.Context(), "goals.start", protocol.StartGoalRequest{
		SessionKey: pursued.Key(), SlotVersion: emptyGoalSlot(t, r.api, pursued.Key()).Version, Objective: goalObjective,
	})
	if err != nil {
		t.Fatal(err)
	}
	awaitGoalSlot(t, r.api, pursued.Key(), "report the block", func(slot *protocol.GoalSlot) bool {
		return slot.Current != nil && slot.Current.Status == protocol.GoalBlocked && slot.Current.CurrentRunID == ""
	})

	before := listedInstallations(r)
	r.close()

	for name := range cfg.distribution.Packages {
		rebuildPackage(t, filepath.Join(cfg.deployment.PluginDirectory(), name))
	}
	updated.Store(true)
	r = reopenPluginRuntime(t, r, &cfg)
	for name, installation := range listedInstallations(r) {
		if installation.ID != before[name].ID || installation.Selected.Digest == before[name].Selected.Digest {
			t.Fatalf("%s did not update in place: %+v", name, installation)
		}
	}

	t.Run("a reviewed plan is approved and revised", func(t *testing.T) {
		pending := r.pendingRequest(planRun, protocol.RequestPlanReview)
		r.respond(decision(pending, protocol.DecisionApprovePlan), fixtureCommandKey("approve-plan"))
		finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, planRun), "").(*protocol.RunDetail).Run
		if finished.Outcome == nil || finished.Outcome.Kind != "completed" {
			t.Fatalf("the approved plan did not run to its end: %+v", finished.Outcome)
		}
		if mode := reviewedMode(t, r.api, planned.ID); mode.PlanOnly {
			t.Fatal("the approval left the session read-only")
		}
		plan := r.must("plans.get", protocol.GetPlanRequest{SessionKey: planned.Key()}, "").(*protocol.Plan)
		if plan == nil || len(plan.Steps) != 1 || plan.Steps[0].Status != protocol.PlanStatusCompleted {
			t.Fatalf("the plan could not be revised: %+v", plan)
		}
	})
	t.Run("a blocked goal resumes and completes", func(t *testing.T) {
		slot := r.must("goals.get", pursued.Key(), "").(*protocol.GoalSlot)
		if slot.Current == nil || slot.Current.GoalID != started.GoalID {
			t.Fatalf("the goal did not survive the update: %+v", slot)
		}
		if _, err := r.api.command[*protocol.Goal](t.Context(), "goals.resume", slot.Current.GoalTarget); err != nil {
			t.Fatal(err)
		}
		ended := awaitGoalSlot(t, r.api, pursued.Key(), "complete the goal", func(slot *protocol.GoalSlot) bool { return slot.Current == nil })
		if ended.Last == nil || ended.Last.GoalID != started.GoalID || ended.Last.Cause != protocol.GoalEndFulfilled {
			t.Fatalf("the goal ended as %+v", ended.Last)
		}
	})
}

// nextScriptedCall makes the first scripted call that has no result yet.
func nextScriptedCall(request *chat.Request, done string, calls ...chat.ToolCall) (*chat.Response, error) {
	results := clonedToolResults(request.Messages)
	for _, call := range calls {
		index := slices.IndexFunc(results, func(result chat.ToolResult) bool { return result.ID == call.ID })
		if index < 0 {
			return toolCallResponse(deferredToolCall(request, "discover-"+call.ID, call)), nil
		}
		if results[index].IsError {
			return nil, fmt.Errorf("%s failed: %+v", call.ID, results[index].Output)
		}
	}
	return completedTextResponse(done), nil
}

func awaitGoalSlot(t *testing.T, api *protocolFixture, key protocol.SessionKey, phase string, settled func(*protocol.GoalSlot) bool) *protocol.GoalSlot {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	_, changes, err := api.subscribe[*protocol.CatalogStart, protocol.CatalogEvent](ctx, "runtime.watch", protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicGoals}}})
	if err != nil {
		t.Fatal(err)
	}
	read := func() *protocol.GoalSlot {
		t.Helper()
		slot, err := api.query[*protocol.GoalSlot](t.Context(), "goals.get", key)
		if err != nil {
			t.Fatal(err)
		}
		return slot
	}
	slot := read()
	if settled(slot) {
		return slot
	}
	for _, err := range changes {
		if err != nil {
			break
		}
		if slot = read(); settled(slot) {
			return slot
		}
	}
	t.Fatalf("goal did not %s within %s: %+v", phase, time.Duration(lifecycleWaitBudget(t)), slot.Current)
	return nil
}

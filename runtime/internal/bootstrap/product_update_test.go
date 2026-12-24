package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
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
		skillRequest  = "Propose a skill for upload reviews."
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
		case asked(skillRequest):
			return nextScriptedCall(request, "The skill is proposed.", chat.ToolCall{ID: "skill", Name: string(builtin.ProposeSkill),
				Arguments: `{"scope":"user","name":"upload-review","description":"Review upload changes","instructions":"Check the size limit."}`})
		}
		return completedTextResponse("Rate this reply."), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := distributionRuntime(t, `{
        "packages":{"plans":true,"goals":true,"skills":true,"hooks":true,"feedback":true},
        "providers":[
            {"package":"flame.plans","contribution":"plan-workflow"},
            {"package":"flame.goals","contribution":"goal-workflow"},
            {"package":"flame.skills","contribution":"skill-learning"},
            {"package":"flame.hooks","contribution":"hook-provider"},
            {"package":"flame.feedback","contribution":"feedback"}
        ],
        "workspaceTools":"read-only"
    }`)
	cfg.modelProviders = testChatResolver(client)
	if err := os.Mkdir(filepath.Join(cfg.defaultWorkspacePath, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	writeHookSource(t, cfg.defaultWorkspacePath, `{"hooks":[{"event":"UserPromptSubmit","inject":"trusted project"}]}`)

	r := poMCPOpen(t, cfg)
	workspace := protocol.WorkspaceRequest{WorkspaceID: testWorkspaceID(t, r.api, cfg.defaultWorkspacePath)}
	create := func(title string) *protocol.SessionInfo {
		t.Helper()
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: workspace.WorkspaceID, Title: title}}, fixtureCommandKey("create-"+title)).(*protocol.SessionInfo)
	}
	planned, pursued, taught, rated := create("Plan"), create("Goal"), create("Skill"), create("Rating")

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

	r.runText(taught.ID, skillRequest, fixtureCommandKey("skill"))
	proposals := protocol.ListSkillProposalsRequest{WorkspaceID: workspace.WorkspaceID, Status: protocol.ProposalOpen}
	if open := r.must(delivery.SkillsProposalsList, proposals, "").(*protocol.Page[protocol.SkillProposal]).Data; len(open) != 1 {
		t.Fatalf("open skill proposals before the update: %+v", open)
	}

	hooks := r.must("hooks.list", workspace, "").(*protocol.Hooks)
	r.must("hooks.setTrust", protocol.SetHookTrustRequest{WorkspaceID: workspace.WorkspaceID, Version: hooks.Version, Trusted: true}, fixtureCommandKey("trust-hooks"))

	ratedRun := r.runText(rated.ID, "Answer me.", fixtureCommandKey("reply"))
	rate := func(payload, supersedes, key string) protocol.OperationResult {
		t.Helper()
		items := r.must("items.list", protocol.ListItemsRequest{SessionKey: rated.Key(), RunID: ratedRun, Order: protocol.ItemOrderAsc}, "").(*protocol.Page[protocol.Item])
		index := slices.IndexFunc(items.Data, func(item protocol.Item) bool { return item.Kind == protocol.ItemAssistant })
		if index < 0 {
			t.Fatalf("no reply to rate: %+v", items.Data)
		}
		reply := items.Data[index]
		return r.invoke("feedback.record", protocol.FeedbackRequest{SessionKey: rated.Key(), Observation: protocol.Observation{
			Target: protocol.Ref{Type: "Item", ID: reply.ID}, Digest: reply.EvidenceDigest,
			Source: *r.role(pluginsdk.FeedbackReference).Resolved, Payload: []byte(payload), SupersedesID: supersedes,
		}}, key)
	}
	first := rate(`{"rating":"negative"}`, "", fixtureCommandKey("rate"))
	if first.Failure != nil {
		t.Fatal(first.Failure)
	}
	updated.Store(true)
	r = updateProduct(t, r, &cfg, listedInstallations(r))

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
	t.Run("an open skill proposal is published", func(t *testing.T) {
		open := r.must(delivery.SkillsProposalsList, proposals, "").(*protocol.Page[protocol.SkillProposal]).Data
		if len(open) != 1 {
			t.Fatalf("the update dropped the open proposal: %+v", open)
		}
		published := r.must(delivery.SkillsReview, reviewSkill(open[0], protocol.SkillApprove), fixtureCommandKey("publish-skill")).(*protocol.Publication)
		if published.State != protocol.PublicationPublished {
			t.Fatalf("publication = %+v", published)
		}
	})
	t.Run("trusted hooks stay trusted", func(t *testing.T) {
		if hooks := r.must("hooks.list", workspace, "").(*protocol.Hooks); !hooks.Trusted {
			t.Fatalf("unchanged hooks lost the user's trust: %+v", hooks)
		}
	})
	t.Run("a rating can be changed", func(t *testing.T) {
		if changed := rate(`{"rating":"positive"}`, first.Value.(*protocol.Annotation).ID, fixtureCommandKey("change-rating")); changed.Failure != nil {
			t.Fatalf("the earlier rating belongs to nobody: %v", changed.Failure)
		}
	})
}

func TestInterruptedConnectorWorkSettlesAcrossAProductUpdate(t *testing.T) {
	remote := poMCPRemote(t, "record")
	cfg := distributionRuntime(t, `{
        "packages":{"mcp":true},
        "providers":[{"package":"flame.mcp","contribution":"external-servers"}],
        "workspaceTools":"read-only"
    }`)
	r := poMCPOpen(t, cfg)
	before := listedInstallations(r)
	server := r.createUserServer(protocol.MCPServerDraft{
		Name: "uploads", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote},
		HandshakeMS: 5000,
	}, fixtureCommandKey("add-server"))
	connected := func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" }
	r.poMCPTools(&server, connected)

	connector := authorizationCrashStore(t, filepath.Join(cfg.stores.DataDirectory, "plugins", "data", before["flame.mcp"].ID, "external-servers.db"))
	if _, err := connector.ExecContext(t.Context(), `CREATE TRIGGER refuse_sign_in_outcome BEFORE UPDATE OF status ON attempts
		WHEN NEW.status='succeeded' BEGIN SELECT RAISE(ABORT, 'sign-in outcome refused'); END`); err != nil {
		t.Fatal(err)
	}
	store, err := persistencefixture.OpenRawSQL(cfg.stores.DataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	signIn := r.must(delivery.MCPAuthorizationAttemptsCreate, r.serverTarget(server), fixtureCommandKey("sign-in")).(*protocol.MCPAuthorization)
	awaitPrivateAuthorizationSuccess(t, store, `SELECT outcome FROM pending_mcp_authorization_finishes WHERE attempt=?`, signIn.ID)

	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	describe := protocol.UpdateMCPServerRequest{MCPServerTarget: r.serverTarget(server), Description: new("Upload records")}
	if interrupted := r.invoke(delivery.MCPServersUpdate, describe, fixtureCommandKey("describe")); !errors.Is(interrupted.Failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("the server change was not interrupted: %+v", interrupted)
	}
	r.close()
	allowReceipt()
	if _, err := connector.ExecContext(t.Context(), "DROP TRIGGER refuse_sign_in_outcome"); err != nil {
		t.Fatal(err)
	}
	r = updateProduct(t, r, &cfg, before)

	if attempt := awaitMCPAuthorization(t, r, signIn.ID); attempt.State != protocol.MCPAuthorizationConnected {
		t.Fatalf("the finished sign-in was recorded as %+v", attempt)
	}
	if described := r.must(delivery.MCPServersUpdate, describe, fixtureCommandKey("describe")).(*protocol.MCPServer); described.Description != *describe.Description {
		t.Fatalf("the interrupted change settled as %+v", described)
	}
	r.must(delivery.MCPServersUpdate, protocol.UpdateMCPServerRequest{MCPServerTarget: r.serverTarget(server), Description: new("Uploads")}, fixtureCommandKey("describe-again"))
	r.poMCPTools(&server, connected)
}

func updateProduct(t *testing.T, r *poMCPRuntime, cfg *assemblyConfig, before map[string]protocol.PluginInstallation) *poMCPRuntime {
	t.Helper()
	r.close()
	for name := range cfg.distribution.Packages {
		rebuildPackage(t, filepath.Join(cfg.deployment.PluginDirectory(), name))
	}
	r = reopenPluginRuntime(t, r, cfg)
	for name, installation := range listedInstallations(r) {
		if installation.ID != before[name].ID || installation.Selected.Digest == before[name].Selected.Digest {
			t.Fatalf("%s did not update in place: %+v", name, installation)
		}
	}
	return r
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

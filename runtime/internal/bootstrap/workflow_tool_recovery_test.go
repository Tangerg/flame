package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	coretool "github.com/Tangerg/scope/core/tool"
)

func TestSessionApprovalModeTracksTheRuntimeDefaultAndPlan(t *testing.T) {
	model, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("Approval scope"), nil
		}
		for _, next := range []chat.ToolCall{
			{ID: "enter-plan", Name: string(builtin.EnterPlanMode), Arguments: `{}`},
			{ID: "write-plan", Name: string(builtin.SetPlan), Arguments: `{"steps":[{"description":"Read the notes","status":"pending"}]}`},
			{ID: "approve-plan", Name: string(builtin.ExitPlanMode), Arguments: `{"revision":1}`},
		} {
			result := toolResultNamed(request, next.Name)
			if result == nil {
				return toolCallResponse(next), nil
			}
			if result.IsError {
				return nil, fmt.Errorf("%s returned an error: %+v", next.Name, result)
			}
		}
		for _, result := range clonedToolResults(request.Messages) {
			if result.ID == "second-review" {
				return completedTextResponse("Plan approved"), nil
			}
		}
		review := toolResultNamed(request, string(builtin.ExitPlanMode))
		if len(review.Output.Content) != 1 || !strings.Contains(review.Output.Content[0].Text, "check the notes first") {
			t.Errorf("request for changes lost the user's intent: %+v", review.Output)
		}
		return toolCallResponse(chat.ToolCall{ID: "second-review", Name: string(builtin.ExitPlanMode), Arguments: `{"revision":1}`}), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(model)
	runtime := poMCPOpen(t, cfg)
	activateWorkflow(runtime, filepath.Join(firstPartyPackages, "plans"), "approval-plan", planworkflow.Reference, "plan-workflow")
	ctx := t.Context()
	api := runtime.api
	setDefault := func(mode protocol.ApprovalMode) {
		t.Helper()
		if _, err := api.command[*protocol.Policy](ctx, "policy.setMode", protocol.SetApprovalModeRequest{Version: reviewedPolicy(t, api).Version, Mode: mode}); err != nil {
			t.Fatal(err)
		}
	}
	create := func(title string) string {
		t.Helper()
		session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: title}})
		if err != nil {
			t.Fatal(err)
		}
		return session.ID
	}
	readMode := func(sessionID string) (*protocol.EffectiveMode, error) {
		return runtime.Endpoint().Call[protocol.GetSessionRequest, *protocol.EffectiveMode](
			ctx, delivery.Name("policy.effective"), protocol.GetSessionRequest{SessionID: sessionID}, protocol.CommandOptions{},
		)
	}
	checkMode := func(sessionID string, want protocol.ApprovalMode, plan bool) {
		t.Helper()
		result, err := readMode(sessionID)
		if err != nil || result == nil || result.Base != want || result.PlanOnly != plan {
			t.Fatalf("Session %s mode = %+v, %v; want %s", sessionID, result, err, want)
		}
	}
	setDefault(protocol.ApprovalModeBalanced)
	planning, regular := create("Planning"), create("Regular")
	checkMode(planning, protocol.ApprovalModeBalanced, false)
	checkMode(regular, protocol.ApprovalModeBalanced, false)
	watchContext, cancelWatch := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer cancelWatch()
	_, notices, err := api.subscribe[*protocol.CatalogStart, protocol.CatalogEvent](watchContext, "runtime.watch", protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicPolicy}}})
	if err != nil {
		t.Fatal(err)
	}
	nextNotice, stopNotices := iter.Pull2(notices)
	defer stopNotices()
	awaitChange := func(session string) {
		t.Helper()
		for {
			notice, err, ok := nextNotice()
			if !ok || err != nil || notice.Invalidate == nil || notice.Invalidate.Topic.Name != protocol.TopicPolicy {
				t.Fatalf("expected an approvals change for %q, got %+v, %v", session, notice, err)
			}
			ref := notice.Invalidate.Ref
			if session == "" && ref == nil || ref != nil && ref.Type == "Session" && ref.ID == session {
				return
			}
		}
	}
	opened, events, err := api.startObserved(ctx, planning, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Propose a read-only plan"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	planningEvents := events
	awaitChange(planning)
	checkMode(planning, protocol.ApprovalModeBalanced, true)
	checkMode(regular, protocol.ApprovalModeBalanced, false)
	awaitBoundary(t, planningEvents, "park for Plan approval")
	if result := runtime.Endpoint().Invoke(ctx, delivery.Name("policy.setPlanMode"), protocol.SetPlanModeRequest{
		SessionID: planning, Version: reviewedMode(t, api, planning).Version, Enabled: false,
	}, protocol.CommandOptions{IdempotencyKey: "manual-exit-while-waiting"}); !errors.Is(result.Failure, protocol.ErrSessionBusy) {
		t.Fatalf("manual exit during plan review = %+v, want session busy", result)
	}
	setDefault(protocol.ApprovalModeSafe)
	awaitChange("")
	checkMode(planning, protocol.ApprovalModeSafe, true)
	checkMode(regular, protocol.ApprovalModeSafe, false)

	resumeReview := func(verdict protocol.AnswerDecision, reason string) *sessionObservation {
		t.Helper()
		pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: opened.RunID})
		if err != nil || len(pending.Data) != 1 || pending.Data[0].Kind != protocol.RequestPlanReview {
			t.Fatalf("Plan review was not pending: %+v, %v", pending, err)
		}
		answer := decision(pending.Data[0], verdict)
		answer.Answers[0].Reason = reason
		_, replies, err := api.respondObserved(ctx, answer)
		if err != nil {
			t.Fatal(err)
		}
		return replies
	}
	awaitBoundary(t, resumeReview(protocol.DecisionRequestChanges, "check the notes first"), "request Plan changes")
	checkMode(planning, protocol.ApprovalModeSafe, true)
	resumedEvents := resumeReview(protocol.DecisionApprovePlan, "")
	awaitChange(planning)
	checkMode(planning, protocol.ApprovalModeSafe, false)
	awaitBoundary(t, resumedEvents, "complete Plan approval")
	if _, err := api.command[*protocol.Removed](ctx, "sessions.delete", deletionRequest(t, api, regular)); err != nil {
		t.Fatal(err)
	}
	if result, err := readMode(regular); !errors.Is(err, protocol.ErrNotFound) {
		t.Fatalf("deleted Session mode = %+v, %v; want missing Session", result, err)
	}
}

func TestWaitingRunKeepsItsOriginalWorkflowTools(t *testing.T) {
	const freshInput = "Start a new Run with the selected Plan workflow."
	model, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("Workflow tools"), nil
		}
		hasTool := func(name builtin.Name) bool {
			return slices.ContainsFunc(request.Tools, func(tool coretool.Definition) bool {
				return tool.Name == string(name)
			})
		}
		fresh := slices.ContainsFunc(request.Messages, func(message chat.Message) bool {
			return message.Role == chat.RoleUser && message.Text() == freshInput
		})
		for _, name := range []builtin.Name{builtin.SetPlan, builtin.EnterPlanMode, builtin.ExitPlanMode} {
			if found := hasTool(name); found != fresh {
				return nil, fmt.Errorf("model tool %s availability for new Run=%t was %t, want %t", name, fresh, found, fresh)
			}
		}
		if found := hasTool(builtin.CreateGoal); found == fresh {
			return nil, fmt.Errorf("model tool %s availability for new Run=%t was %t, want %t", builtin.CreateGoal, fresh, found, !fresh)
		}
		if fresh {
			return completedTextResponse("The new Run has the Plan workflow."), nil
		}
		if toolResultNamed(request, string(builtin.AskUser)) != nil {
			return completedTextResponse("Resumed with the original tools."), nil
		}
		return toolCallResponse(chat.ToolCall{
			ID: "ask-before-plan-selection", Name: string(builtin.AskUser),
			Arguments: `{"questions":[{"question":"May the original Run continue?"}]}`,
		}), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(model)
	runtime := poMCPOpen(t, cfg)
	ctx := t.Context()
	session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Original workflow tools"}})
	if err != nil {
		t.Fatal(err)
	}
	start := func(text string) string {
		t.Helper()
		opened, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: text}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitBoundary(t, events, text)
		return opened.RunID
	}
	goals := activateWorkflow(runtime, filepath.Join(firstPartyPackages, "goals"), "goals-before-capture", goalworkflow.Reference, "goal-workflow")
	original := start("Ask before changing the workflow tools.")
	pending, err := runtime.api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: original})
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("original Run did not park with its question: %+v, %v", pending, err)
	}
	question := pending.Data[0]
	runtime.must(delivery.PluginsSetEnablement, runtime.enablement(goals.ID, false), "withdraw-goals-after-capture")
	activateWorkflow(runtime, filepath.Join(firstPartyPackages, "plans"), "plans-after-capture", planworkflow.Reference, "plan-workflow")
	runtime = reopenPluginRuntime(t, runtime, &cfg)
	_, events, err := runtime.api.respondObserved(ctx, replyTo(question, "Proceed"))
	if err != nil {
		t.Fatalf("resume original Run after changing workflow selection: %v", err)
	}
	awaitBoundary(t, events, "the original Run to finish")
	requireCompletion := func(id string) {
		t.Helper()
		finished, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, runtime.api, id))
		if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("Run %s did not complete: %+v, %v", id, finished, err)
		}
	}
	requireCompletion(original)
	requireCompletion(start(freshInput))
}

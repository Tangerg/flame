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
		if len(review.Output.Content) != 1 || !strings.Contains(review.Output.Content[0].Text, "skipped") {
			t.Errorf("skipped review changed the user's intent: %+v", review.Output)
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
	ctx := protocolLifecycleContext(t.Context())
	api := runtime.api
	setDefault := func(mode protocol.ApprovalMode) {
		t.Helper()
		if _, err := api.SetApprovalMode(ctx, protocol.SetApprovalModeRequest{Mode: mode}); err != nil {
			t.Fatal(err)
		}
	}
	create := func(title string) string {
		t.Helper()
		session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Title: title})
		if err != nil {
			t.Fatal(err)
		}
		return session.ID
	}
	readMode := func(sessionID string) (*protocol.SessionApprovalModeResult, error) {
		return runtime.Endpoint().Call[protocol.GetSessionRequest, *protocol.SessionApprovalModeResult](
			ctx, delivery.Name("approval.getSessionMode"), protocol.GetSessionRequest{SessionID: sessionID}, protocol.CallMetadata{},
		)
	}
	checkMode := func(sessionID string, want protocol.SessionApprovalMode) {
		t.Helper()
		result, err := readMode(sessionID)
		if err != nil || result == nil || result.Mode != want {
			t.Fatalf("Session %s mode = %+v, %v; want %s", sessionID, result, err, want)
		}
	}
	setDefault(protocol.ApprovalModeBalanced)
	planning, regular := create("Planning"), create("Regular")
	checkMode(planning, protocol.SessionApprovalModeBalanced)
	checkMode(regular, protocol.SessionApprovalModeBalanced)
	watchContext, cancelWatch := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer cancelWatch()
	_, notices, err := api.SubscribeRuntime(watchContext, protocol.RuntimeSubscribeRequest{Topics: []protocol.RuntimeTopic{protocol.TopicApprovalsChanged}})
	if err != nil {
		t.Fatal(err)
	}
	nextNotice, stopNotices := iter.Pull2(notices)
	defer stopNotices()
	awaitChange := func() {
		t.Helper()
		if notice, err, ok := nextNotice(); !ok || err != nil || notice.Type != protocol.RuntimeApprovalsChanged {
			t.Fatalf("expected an approvals change, got %+v, %v", notice, err)
		}
	}
	opened, events, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: planning,
		Input:     []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Propose a read-only plan"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	planningEvents := collectRunEvents(events)
	awaitChange()
	checkMode(planning, protocol.SessionApprovalModePlan)
	checkMode(regular, protocol.SessionApprovalModeBalanced)
	waitForRunEvents(t, planningEvents, "park for Plan approval")
	if result := runtime.Endpoint().Invoke(ctx, delivery.Name("approval.setPlanMode"), protocol.SetPlanModeRequest{
		SessionID: planning, Enabled: false,
	}, protocol.CallMetadata{IdempotencyKey: "manual-exit-while-waiting"}); !errors.Is(result.Failure, protocol.ErrSessionBusy) {
		t.Fatalf("manual exit during plan review = %+v, want session busy", result)
	}
	setDefault(protocol.ApprovalModeSafe)
	awaitChange()
	checkMode(planning, protocol.SessionApprovalModePlan)
	checkMode(regular, protocol.SessionApprovalModeSafe)

	resumeReview := func(answer []string) <-chan runEventCollection {
		t.Helper()
		pending, err := api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: opened.RunID})
		if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
			t.Fatalf("Plan approval was not pending: %+v, %v", pending, err)
		}
		_, replies, err := api.ResumeRun(ctx, protocol.ResumeRunRequest{
			RunID: opened.RunID,
			Responses: []protocol.InterruptResponse{{
				ItemID:   pending.Data[0].Interrupts[0].ItemID,
				Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseAnswer, Answers: [][]string{answer}},
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return collectRunEvents(replies)
	}
	waitForRunEvents(t, resumeReview(nil), "skip Plan review")
	checkMode(planning, protocol.SessionApprovalModePlan)
	resumedEvents := resumeReview([]string{"Approve"})
	awaitChange()
	checkMode(planning, protocol.SessionApprovalModeSafe)
	waitForRunEvents(t, resumedEvents, "complete Plan approval")
	if err := api.DeleteSession(ctx, regular); err != nil {
		t.Fatal(err)
	}
	if result, err := readMode(regular); !errors.Is(err, protocol.ErrSessionNotFound) {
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
	ctx := protocolLifecycleContext(t.Context())
	session, err := runtime.api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "Original workflow tools"})
	if err != nil {
		t.Fatal(err)
	}
	start := func(text string) string {
		t.Helper()
		opened, events, err := runtime.api.StartRun(ctx, protocol.StartRunRequest{
			SessionID: session.ID,
			Input:     []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: text}},
		})
		if err != nil {
			t.Fatal(err)
		}
		waitForRunEvents(t, collectRunEvents(events), text)
		return opened.RunID
	}
	goals := activateWorkflow(runtime, filepath.Join(firstPartyPackages, "goals"), "goals-before-capture", goalworkflow.Reference, "goal-workflow")
	original := start("Ask before changing the workflow tools.")
	pending, err := runtime.api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: original})
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
		t.Fatalf("original Run did not park with its question: %+v, %v", pending, err)
	}
	question := pending.Data[0].Interrupts[0].ItemID
	runtime.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: goals.ID, Enabled: false}, "withdraw-goals-after-capture")
	activateWorkflow(runtime, filepath.Join(firstPartyPackages, "plans"), "plans-after-capture", planworkflow.Reference, "plan-workflow")
	runtime = reopenPluginRuntime(t, runtime, &cfg)
	_, events, err := runtime.api.ResumeRun(ctx, protocol.ResumeRunRequest{
		RunID: original,
		Responses: []protocol.InterruptResponse{{
			ItemID: question, Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseAnswer, Answers: [][]string{{"Proceed"}}},
		}},
	})
	if err != nil {
		t.Fatalf("resume original Run after changing workflow selection: %v", err)
	}
	waitForRunEvents(t, collectRunEvents(events), "the original Run to finish")
	requireCompletion := func(id string) {
		t.Helper()
		finished, err := runtime.api.GetRun(ctx, protocol.GetRunRequest{RunID: id})
		if err != nil || finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
			t.Fatalf("Run %s did not complete: %+v, %v", id, finished, err)
		}
	}
	requireCompletion(original)
	requireCompletion(start(freshInput))
}

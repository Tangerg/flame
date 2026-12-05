package bootstrap

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/builtin"
	"github.com/Tangerg/flame/packages/go-sdk/goalworkflow"
	"github.com/Tangerg/flame/packages/go-sdk/planworkflow"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	coretool "github.com/Tangerg/scope/core/tool"
)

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
			Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: text}},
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

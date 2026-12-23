package bootstrap

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	coretool "github.com/Tangerg/scope/core/tool"
)

func TestGoalCreatedByTheModelContinuesAfterItsRun(t *testing.T) {
	const objective = "Make every empty key return an error."
	pursued := make(chan struct{})
	pursue := sync.OnceFunc(func() { close(pursued) })
	model, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		ownedByGoal := slices.ContainsFunc(request.Tools, func(tool coretool.Definition) bool {
			return tool.Name == string(builtin.ReportGoalOutcome)
		})
		switch {
		case len(request.Tools) == 0:
			return completedTextResponse("Empty keys"), nil
		case ownedByGoal:
			pursue()
			if toolResultNamed(request, string(builtin.ReportGoalOutcome)) != nil {
				return completedTextResponse("Every empty key returns an error."), nil
			}
			return toolCallResponse(chat.ToolCall{ID: "report", Name: string(builtin.ReportGoalOutcome), Arguments: `{"outcome":"completed"}`}), nil
		case toolResultNamed(request, string(builtin.CreateGoal)) != nil:
			return completedTextResponse("The goal keeps working after this reply."), nil
		default:
			return toolCallResponse(chat.ToolCall{ID: "create", Name: string(builtin.CreateGoal), Arguments: `{"objective":"` + objective + `"}`}), nil
		}
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(model)
	runtime := poMCPOpen(t, cfg)
	poMCPActivate(runtime, filepath.Join(firstPartyPackages, "goals"))
	ctx := t.Context()
	session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Model creates a Goal"}})
	if err != nil {
		t.Fatal(err)
	}
	opened, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Keep going until every empty key returns an error."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "the Run that creates the Goal")
	finished, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, runtime.api, opened.RunID))
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run that created the Goal = %+v, %v; want completed", finished, err)
	}
	waitForSignal(t, pursued, "the first Run owned by the Goal")
	slot, err := runtime.api.query[*protocol.GoalSlot](ctx, "goals.get", session.Key())
	if err != nil || slot.Current == nil || slot.Current.Objective != objective {
		t.Fatalf("Goal = %+v, %v; want the objective the model set", slot, err)
	}
}

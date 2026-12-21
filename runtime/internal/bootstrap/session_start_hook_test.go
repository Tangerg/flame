package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestSessionStartHookFollowsTheFirstAdmittedRun(t *testing.T) {
	const initialization = "Initialize the workspace context once"
	const refusal = "fixture refuses the first prompt"
	const firstPrompt = "The first admitted prompt"
	const nextPrompt = "The later prompt after restart"
	const initializationRule = `{"event":"SessionStart","inject":"` + initialization + `"}`
	const refusalRule = `{"event":"UserPromptSubmit","command":"printf '%s' '{\"decision\":\"deny\",\"reason\":\"` + refusal + `\"}'"}`
	inputs := make(chan string, 2)
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		for index := len(request.Messages) - 1; index >= 0; index-- {
			message := request.Messages[index]
			prompt := message.Text()
			if message.Role == chat.RoleUser && (strings.Contains(prompt, firstPrompt) || strings.Contains(prompt, nextPrompt)) {
				select {
				case inputs <- prompt:
					return completedTextResponse("Workspace inspected"), nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
		}
		return nil, fmt.Errorf("model request did not contain a prompt")
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	writeHookSource(t, cfg.userHome, `{"hooks":[`+initializationRule+`,`+refusalRule+`]}`)
	runtime := poMCPOpen(t, cfg)
	activateHookProvider(t, runtime.api)
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Session startup hooks"}}, fixtureCommandKey("create-hook-session")).(*protocol.SessionInfo)
	start := func(key, prompt string) protocol.OperationResult {
		watch := observeBefore(t, t.Context(), runtime.api, session.ID)
		result := runtime.Endpoint().Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{
			Target: existingTarget(&watch.view.Info),
			Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: prompt}},
		}, protocol.CommandOptions{IdempotencyKey: key})
		if result.Failure == nil {
			watch.rootID = result.Value.(*protocol.Started).RunID
			awaitBoundary(t, watch, "admitted model input")
		}
		return result
	}
	if rejected := start(fixtureCommandKey("refused-opening"), "The original prompt"); !strings.Contains(fmt.Sprint(errors.Unwrap(rejected.Failure)), refusal) {
		t.Fatalf("first opening did not reach the prompt hook: %v", rejected.Failure)
	}
	page := runtime.must(delivery.RunsList, protocol.ListRunsRequest{SessionID: session.ID}, "").(*protocol.Page[protocol.Run])
	if len(page.Data) != 0 {
		t.Fatalf("a rejected prompt opened a Run: %+v", page.Data)
	}

	writeHookSource(t, cfg.userHome, `{"hooks":[`+initializationRule+`]}`)
	first := admittedModelInput(t, start("first-admitted-opening", firstPrompt), inputs)
	if !strings.Contains(first, initialization) || !strings.Contains(first, firstPrompt) {
		t.Fatalf("first admitted model input = %q, want the startup hook and prompt", first)
	}
	runtime = reopenPluginRuntime(t, runtime, &cfg)
	if later := admittedModelInput(t, start(fixtureCommandKey("opening-after-restart"), nextPrompt), inputs); later != nextPrompt {
		t.Fatalf("later model input = %q, want %q", later, nextPrompt)
	}
}

func admittedModelInput(t *testing.T, result protocol.OperationResult, inputs <-chan string) string {
	t.Helper()
	if result.Failure != nil {
		t.Fatal(result.Failure)
	}

	select {
	case called := <-inputs:
		return called
	default:
		t.Fatal("Run did not reach the model")
		return ""
	}
}

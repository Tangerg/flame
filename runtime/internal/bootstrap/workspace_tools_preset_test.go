package bootstrap

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/builtin"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestWorkspaceToolPresetAppliesToNewRunsAndKeepsTheWaitingRun(t *testing.T) {
	const newPrompt = "Review new evidence with the read-only workspace profile."
	const selectedInstructions = "Use the selected workspace's review guide."
	const siblingInstructions = "Use the sibling workspace's release guide."
	checkWorkspaceTools := func(request *chat.Request, coding, shell bool) error {
		if !requestContainsText(request, selectedInstructions) || requestContainsText(request, siblingInstructions) {
			return fmt.Errorf("request did not retain the selected workspace instructions")
		}
		for _, name := range []builtin.Name{builtin.Read, builtin.Glob, builtin.Grep} {
			if !hasToolDefinition(request.Tools, string(name)) {
				return fmt.Errorf("request lost the workspace read tool %s", name)
			}
		}
		for _, name := range []builtin.Name{builtin.Edit, builtin.ApplyPatch} {
			if offered := hasToolDefinition(request.Tools, string(name)); offered != coding {
				return fmt.Errorf("workspace tool %s offered=%t, want %t", name, offered, coding)
			}
		}
		for _, name := range []builtin.Name{builtin.Shell, builtin.ReadShellOutput, builtin.StopShell, builtin.ReleaseShell} {
			if offered := hasToolDefinition(request.Tools, string(name)); offered != shell {
				return fmt.Errorf("workspace tool %s offered=%t, want %t", name, offered, shell)
			}
		}
		return nil
	}
	cfg := testRuntimeConfig(t)
	for _, source := range []struct{ name, instructions string }{{"review ", selectedInstructions}, {"review", siblingInstructions}} {
		dir := filepath.Join(cfg.defaultWorkspacePath, source.name)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(source.instructions), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg.defaultWorkspacePath = filepath.Join(cfg.defaultWorkspacePath, "review ")
	useModel := func(call chat.ModelFunc) {
		client, err := chatclient.New(delegateRestartModel{call})
		if err != nil {
			t.Fatal(err)
		}
		cfg.modelProviders = testChatResolver(client)
	}

	cfg.distribution.WorkspaceTools = workspaceToolsCoding
	useModel(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if err := checkWorkspaceTools(request, true, true); err != nil {
			return nil, err
		}
		return toolCallResponse(chat.ToolCall{
			ID: "workspace-tools-question", Name: string(builtin.AskUser),
			Arguments: `{"questions":[{"question":"Continue reviewing the evidence?"}]}`,
		}), nil
	})
	r := poMCPOpen(t, cfg)
	ctx := protocolLifecycleContext(t.Context())
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Research evidence"}, "research-session").(*protocol.Session)
	start := func(prompt string) string {
		t.Helper()
		started, events, err := r.api.StartRun(ctx, protocol.StartRunRequest{
			SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: prompt}},
		})
		if err != nil {
			t.Fatal(err)
		}
		waitForRunEvents(t, collectRunEvents(events), prompt)
		return started.RunID
	}
	original := start("Review the evidence and ask before continuing.")
	pending, err := r.api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: original})
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
		run := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: original}, "").(*protocol.RunRef)
		t.Fatalf("original Run did not wait for its question: interrupts=%+v, error=%v, Run=%s", pending, err, generatedJSON(t, run))
	}

	cfg.distribution.WorkspaceTools = workspaceToolsReadOnly
	useModel(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		coding := !requestContainsText(request, newPrompt)
		if err := checkWorkspaceTools(request, coding, coding); err != nil {
			return nil, err
		}
		return completedTextResponse("Finished with the admitted workspace tools."), nil
	})
	r = reopenPluginRuntime(t, r, &cfg)
	resumed, events, err := r.api.ResumeRun(ctx, protocol.ResumeRunRequest{
		RunID: original,
		Responses: []protocol.InterruptResponse{{
			ItemID: pending.Data[0].Interrupts[0].ItemID,
			Response: protocol.InterruptResponseValue{
				Type: protocol.InterruptResponseAnswer, Answers: [][]string{{"Continue."}},
			},
		}},
	})
	if err != nil || resumed.RunID != original {
		t.Fatalf("could not resume the original Run: %+v, %v", resumed, err)
	}
	waitForRunEvents(t, collectRunEvents(events), "resumed research")
	for _, id := range []string{original, start(newPrompt)} {
		finished := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: id}, "").(*protocol.RunRef)
		if finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
			t.Fatalf("Run %s failed to use its admitted workspace tools: %+v", id, finished)
		}
	}
	cfg.distribution.WorkspaceTools = workspaceToolsCoding
	cfg.distribution.Shell = ""
	cfg.distribution.WorkspaceGit = nil
	useModel(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if err := checkWorkspaceTools(request, true, false); err != nil {
			return nil, err
		}
		return completedTextResponse("Reviewed using the available workspace tools."), nil
	})
	r = reopenPluginRuntime(t, r, &cfg)
	discovery, err := r.api.Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if feature := discovery.Capabilities.Features[protocol.FeatureGit]; feature.Enabled {
		t.Fatal("distribution without a Git backend advertised Git")
	}
	id := start("Review using the configured file tools.")
	finished := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: id}, "").(*protocol.RunRef)
	if finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
		t.Fatalf("Run failed with the optional backends absent: %+v", finished)
	}
}

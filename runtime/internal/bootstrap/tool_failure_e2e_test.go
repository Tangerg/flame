package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestRuntimeFailedReadOnlyToolsReachTheModelAndTheRunCompletes(t *testing.T) {
	var observed []chat.ToolResult
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("read failures"), nil
		}
		if results := clonedToolResults(request.Messages); len(results) != 0 {
			observed = results
			return completedTextResponse("done"), nil
		}
		return toolBatchResponse(chat.FinishReasonToolCalls, []chat.ToolCall{
			{ID: "missing", Name: "read", Arguments: `{"path":"missing.txt"}`},
			{ID: "pattern", Name: "grep", Arguments: `{"pattern":"("}`},
			{ID: "outside", Name: "glob", Arguments: `{"pattern":"*","path":".."}`},
			{ID: "unknown_root", Name: "grep", Arguments: `{"pattern":"x","path":"absent"}`},
		})
	})}
	stores, r, _, home := newSessionStateE2ERuntime(t, model)
	writeHookSource(t, stores.DataDirectory, `{"hooks":[{"event":"PostToolUse","matcher":"read","command":"cat > read-outcome.json"}]}`)
	activateHookProvider(t, r.api)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, r.api, home), Title: "read-only failures"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	run := r.runText(session.ID, "look around", fixtureCommandKey("read"))
	finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, run), "").(*protocol.RunDetail).Run
	if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run did not complete after the failed reads: %+v", finished.Outcome)
	}
	data, err := os.ReadFile(filepath.Join(home, "read-outcome.json"))
	if err != nil {
		t.Fatal(err)
	}
	var event hook.Input
	if err := json.Unmarshal(data, &event); err != nil {
		t.Fatal(err)
	}
	if event.Reason != "failed" || event.Tool == nil || !strings.Contains(event.Tool.Result, "missing.txt") {
		t.Fatalf("post-tool hook lost the public failure: %s", data)
	}
	missing := map[string]string{
		"missing":      "no such file or directory: missing.txt",
		"pattern":      "invalid grep pattern",
		"outside":      "path outside root",
		"unknown_root": "does not exist",
	}
	for _, result := range observed {
		text, _ := result.Output.Text()
		want, ok := missing[result.ID]
		if !ok || !result.IsError || !strings.Contains(text, want) {
			t.Fatalf("unexpected read result for %s: %q, want error containing %q", result.ID, text, want)
		}
		delete(missing, result.ID)
	}
	if len(missing) != 0 {
		t.Fatalf("model never saw these failed reads: %v", missing)
	}
}

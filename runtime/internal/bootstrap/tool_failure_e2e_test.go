package bootstrap

import (
	"context"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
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
	_, r, _, home := newSessionStateE2ERuntime(t, model)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: home}, Title: "read-only failures"}, "session").(*protocol.Session)
	run := r.runText(session.ID, "look around", "read")
	finished := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: run}, "").(*protocol.RunRef)
	if finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
		t.Fatalf("Run did not complete after the failed reads: %+v", finished.Outcome)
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

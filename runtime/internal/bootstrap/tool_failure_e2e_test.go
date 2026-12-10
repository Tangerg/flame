package bootstrap

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

// A read-only Tool that fails changed nothing, so the model must see why and
// the Run must go on instead of being lost to an unresolved Effect.
func TestRuntimeFailedReadOnlyToolsReachTheModelAndTheRunCompletes(t *testing.T) {
	script := &readOnlyFailureScript{expected: map[string]string{
		"missing":      "no such file or directory: missing.txt",
		"pattern":      "invalid grep pattern",
		"outside":      "path outside root",
		"unknown_root": "does not exist",
	}}
	_, runtime, ctx, home := newSessionStateE2ERuntime(t, delegateRestartModel{chat.ModelFunc(script.Call)})
	api := runtime.api
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: home}, Title: "read-only failures"})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.StartRun(ctx, protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "look around"}}})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "read-only failures")
	finished, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
		t.Fatalf("Run outcome = %+v, want completed", finished.Outcome)
	}
	if script.calls != 2 {
		t.Fatalf("model calls = %d, want the failures delivered to a second call", script.calls)
	}
}

type readOnlyFailureScript struct {
	expected map[string]string
	calls    int
}

func (s *readOnlyFailureScript) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	if len(request.Tools) == 0 {
		message := chat.NewAssistantMessage(chat.NewTextPart("title"))
		return &chat.Response{Output: &chat.Output{Message: &message, FinishReason: chat.FinishReasonStop}}, nil
	}
	s.calls++
	if s.calls > 1 {
		if err := s.verify(request); err != nil {
			return nil, err
		}
		message := chat.NewAssistantMessage(chat.NewTextPart("done"))
		return &chat.Response{Output: &chat.Output{Message: &message, FinishReason: chat.FinishReasonStop}}, nil
	}
	message := chat.NewAssistantMessage(
		chat.NewToolCallPart(chat.ToolCall{ID: "missing", Name: "read", Arguments: `{"path":"missing.txt"}`}),
		chat.NewToolCallPart(chat.ToolCall{ID: "pattern", Name: "grep", Arguments: `{"pattern":"("}`}),
		chat.NewToolCallPart(chat.ToolCall{ID: "outside", Name: "glob", Arguments: `{"pattern":"*","path":".."}`}),
		chat.NewToolCallPart(chat.ToolCall{ID: "unknown_root", Name: "grep", Arguments: `{"pattern":"x","path":"absent"}`}),
	)
	return &chat.Response{Output: &chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}}, nil
}

func (s *readOnlyFailureScript) verify(request *chat.Request) error {
	seen := 0
	for _, message := range request.Messages {
		for _, part := range message.Parts {
			result := part.ToolResult
			if result == nil {
				continue
			}
			want, found := s.expected[result.ID]
			if !found {
				continue
			}
			text, _ := result.Output.Text()
			if !result.IsError || !strings.Contains(text, want) {
				return fmt.Errorf("tool %s result = %q (error %t), want an error naming %q", result.ID, text, result.IsError, want)
			}
			seen++
		}
	}
	if seen != len(s.expected) {
		return fmt.Errorf("model saw %d failed results, want %d", seen, len(s.expected))
	}
	return nil
}

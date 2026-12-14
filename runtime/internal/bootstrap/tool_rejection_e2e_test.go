package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

const planRefusalText = "Plan mode is read-only, so shell is not allowed. Keep investigating with read-only tools, or ask for approval with exit_plan_mode."

func TestRuntimeRejectedToolSurvivesFollowingCallsAndHistoryReads(t *testing.T) {
	for _, test := range []rejectionScript{
		{name: "invalid requests", finish: chat.FinishReasonToolCalls, calls: []chat.ToolCall{
			{ID: "schema", Name: "read", Arguments: `{"shell":"bash"}`},
			{ID: "malformed", Name: "read", Arguments: `{"path":`},
			{ID: "non_object", Name: "read", Arguments: `[]`},
			{ID: "unknown", Name: "unavailable", Arguments: `{}`},
			{ID: "delegate", Name: "delegate_task", Arguments: `{"unexpected":true}`},
		}},
		{name: "truncated", finish: chat.FinishReasonLength, calls: []chat.ToolCall{
			{ID: "truncated", Name: "read", Arguments: `{"path":"unused"}`},
		}},
		{name: "Plan refusal", planMode: true, finish: chat.FinishReasonToolCalls, calls: []chat.ToolCall{
			{ID: "denied", Name: "shell", Arguments: `{"command":"printf denied > denied.txt","description":"Write denied file"}`},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			model := delegateRestartModel{chat.ModelFunc(test.Call)}
			stores, r, ctx, home := newSessionStateE2ERuntime(t, model)
			if err := os.WriteFile(filepath.Join(home, "input.txt"), []byte("content"), 0600); err != nil {
				t.Fatal(err)
			}
			session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: home}, Title: test.name}, "session").(*protocol.Session)
			id := testsupport.MustSessionID(session.ID)
			test.history = func(ctx context.Context) ([]chat.Message, error) { return stores.Conversations.Read(ctx, id) }
			if test.planMode {
				if _, err := stores.ApprovalModes.StartPlanMode(ctx, id); err != nil {
					t.Fatal(err)
				}
			}
			for _, key := range []string{"initial", "continue"} {
				run := r.runText(session.ID, "continue", key)
				finished := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: run}, "").(*protocol.RunRef)
				if finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
					t.Fatalf("Run failed after rejection: %+v", finished.Outcome)
				}
			}
			snapshot, err := r.api.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: session.ID})
			if err != nil {
				t.Fatal(err)
			}
			rejected := 0
			for _, item := range snapshot.Items {
				if item.Tool == nil || item.Error == nil {
					continue
				}
				if rejected >= len(test.calls) || item.Error.Type != protocol.ProblemToolRejected || item.ApprovalDecision != "" {
					t.Fatalf("unexpected Tool failure: %+v", item)
				}
				call := test.calls[rejected]
				rejected++
				if item.Tool.Name != call.Name {
					t.Fatalf("wrong rejected Tool: %+v", item.Tool)
				}
				if test.planMode {
					var accepted map[string]any
					if err := json.Unmarshal([]byte(call.Arguments), &accepted); err != nil {
						t.Fatal(err)
					}
					if item.Tool.ArgumentsText != "" || !reflect.DeepEqual(item.Tool.Arguments, accepted) {
						t.Fatalf("Plan refusal lost its accepted arguments: %+v", item.Tool)
					}
				} else if item.Tool.ArgumentsText != call.Arguments {
					t.Fatalf("lost rejected input for %s: %+v", call.ID, item.Tool)
				}
			}
			if rejected != len(test.calls) {
				t.Fatalf("found %d of %d rejections", rejected, len(test.calls))
			}
			if test.planMode {
				if _, err := os.Stat(filepath.Join(home, "denied.txt")); !os.IsNotExist(err) {
					t.Fatalf("Plan refusal executed the write: %v", err)
				}
			}
		})
	}
}

type rejectionScript struct {
	name     string
	calls    []chat.ToolCall
	finish   chat.FinishReason
	planMode bool
	history  func(context.Context) ([]chat.Message, error)
}

func (test *rejectionScript) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	if len(request.Tools) == 0 {
		return completedTextResponse("tool rejection"), nil
	}
	results := clonedToolResults(request.Messages)
	if len(results) == 0 {
		return toolBatchResponse(test.finish, test.calls)
	}
	messages, err := test.history(ctx)
	if err != nil {
		return nil, err
	}
	if len(results) < len(test.calls) || !reflect.DeepEqual(results, clonedToolResults(messages)) {
		return nil, fmt.Errorf("model received incomplete or uncommitted results: %+v", results)
	}
	for i, call := range test.calls {
		if results[i].ID != call.ID || !results[i].IsError {
			return nil, fmt.Errorf("missing rejection for %s: %+v", call.ID, results[i])
		}
	}
	if test.planMode && !reflect.DeepEqual(results[0].Output, toolcontract.NewTextOutput(planRefusalText)) {
		return nil, fmt.Errorf("Plan refusal lost its recovery instructions: %+v", results[0])
	}
	if len(results) == len(test.calls) {
		return toolCallResponse(chat.ToolCall{ID: "valid", Name: "read", Arguments: `{"path":"input.txt"}`}), nil
	}
	if last := results[len(results)-1]; len(results) != len(test.calls)+1 || last.ID != "valid" || last.IsError {
		return nil, fmt.Errorf("unexpected results after the valid read: %+v", results)
	}
	return completedTextResponse("done"), nil
}

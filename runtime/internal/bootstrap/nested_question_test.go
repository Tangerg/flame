package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func nestedQuestionModel() chat.Model {
	return delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		child, answered := delegatedChildOf(request)
		if answered {
			return completedTextResponse("finished"), nil
		}
		// Both levels reuse the same provider call ID. Only the full process
		// path separates their calls and the question belongs to the leaf.
		switch child {
		case "child work A":
			return toolCallResponse(chat.ToolCall{ID: "branch", Name: string(builtin.DelegateTask), Arguments: `{"summary":"B","instructions":"child work B"}`}), nil
		case "child work B":
			return toolCallResponse(chat.ToolCall{ID: "question", Name: string(builtin.AskUser), Arguments: `{"questions":[{"question":"Continue the grandchild?"}]}`}), nil
		default:
			return toolCallResponse(chat.ToolCall{ID: "branch", Name: string(builtin.DelegateTask), Arguments: `{"summary":"A","instructions":"child work A"}`}), nil
		}
	})}
}

func TestWaitingGrandchildKeepsItsOwnerAcrossRestart(t *testing.T) {
	for _, branch := range []runoutcome.Kind{runoutcome.Completed, runoutcome.Canceled} {
		t.Run(string(branch), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("FLAME_HOME", home)
			ctx := delivery.WithRequestMeta(t.Context(), waitingChildCancellationMeta())
			first, api, _ := openProtocolRuntime(t, nestedQuestionModel())
			session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: home}})
			if err != nil {
				t.Fatal(err)
			}
			root, events, err := api.StartRun(ctx, protocol.StartRunRequest{
				SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "start nested work"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			waitForRunEvents(t, collectRunEvents(events), "grandchild question")
			query := protocol.ListInterruptsRequest{RootRunID: root.RunID}
			pending, err := api.ListInterrupts(ctx, query)
			if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
				t.Fatalf("grandchild did not park the tree: %+v, %v", pending, err)
			}
			question := pending.Data[0].Interrupts[0]
			leaf, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: question.RunID})
			if err != nil || leaf.ParentRunID == "" || leaf.ParentRunID == root.RunID || leaf.RootRunID != root.RunID {
				t.Fatalf("question belongs to the wrong Run: %+v, %v", leaf, err)
			}
			if err := first.Close(); err != nil {
				t.Fatal(err)
			}
			second, api, _ := openProtocolRuntime(t, nestedQuestionModel())
			if branch == runoutcome.Canceled {
				if _, err := api.CancelRun(ctx, protocol.CancelRunRequest{RunID: leaf.ParentRunID, Reason: "cancel the entire branch"}); err != nil {
					t.Fatal(err)
				}
			} else {
				_, result, err := api.ResumeRun(ctx, protocol.ResumeRunRequest{
					RunID: root.RunID,
					Responses: []protocol.InterruptResponse{{ItemID: question.ItemID, Response: protocol.InterruptResponseValue{
						Type: protocol.InterruptResponseAnswer, Answers: [][]string{{"Yes"}},
					}}},
				})
				if err != nil {
					t.Fatal(err)
				}
				waitForRunEvents(t, collectRunEvents(result), "answering the grandchild")
			}
			for _, id := range []string{root.RunID, leaf.ParentRunID, leaf.ID} {
				expected := branch
				if id == root.RunID {
					expected = runoutcome.Completed
				}
				final := waitForProtocolRunTerminal(t, ctx, api, id)
				if final.Outcome == nil || final.Outcome.Type != expected {
					data, _ := json.Marshal(final)
					t.Fatalf("Run %s should be %s: %s", id, expected, data)
				}
			}
			// A terminal Run may still hold the Session during maintenance.
			// Read the durable conversation after that Runtime has shut down.
			if err := second.Close(); err != nil {
				t.Fatal(err)
			}
			_, api, _ = openProtocolRuntime(t, nestedQuestionModel())
			archive, err := api.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: session.ID})
			if err != nil {
				t.Fatal(err)
			}
			results := archivedToolResults(t, archive.Artifact)
			if len(results) != 1 || results[0].ID != "branch" || results[0].IsError != (branch == runoutcome.Canceled) {
				t.Fatalf("unexpected root Tool results after nested delegation: %+v", results)
			}
		})
	}
}

package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func nestedQuestionModel() chat.Model {
	return chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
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
	})
}

func TestWaitingGrandchildKeepsItsOwnerAcrossRestart(t *testing.T) {
	for _, branch := range []runoutcome.Kind{runoutcome.Completed, runoutcome.Canceled} {
		t.Run(string(branch), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("FLAME_HOME", home)
			ctx := t.Context()
			first, api, _ := openProtocolRuntime(t, nestedQuestionModel())
			session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
			if err != nil {
				t.Fatal(err)
			}
			root, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "start nested work"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			awaitBoundary(t, events, "grandchild question")
			query := protocol.ListRequestsRequest{RootRunID: root.RunID}
			pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", query)
			if err != nil || len(pending.Data) != 1 || pending.Data[0].Kind != protocol.RequestQuestion {
				t.Fatalf("grandchild did not park the tree: %+v, %v", pending, err)
			}
			question := pending.Data[0]
			leaf, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: question.SessionKey, RunID: question.RunID})
			if err != nil || leaf.Run.ParentRunID == "" || leaf.Run.ParentRunID == root.RunID || leaf.Run.RootRunID != root.RunID {
				t.Fatalf("question belongs to the wrong Run: %+v, %v", leaf, err)
			}
			if err := first.Close(); err != nil {
				t.Fatal(err)
			}
			_, api, _ = openProtocolRuntime(t, nestedQuestionModel())
			direct, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{
				RootRunID: root.RunID, ParentRunID: root.RunID, IncludeChildren: true,
			})
			if err != nil || len(direct.Data) != 1 || direct.Data[0].ID != leaf.Run.ParentRunID {
				t.Fatalf("direct children after restart: %+v, %v", direct, err)
			}
			items, err := api.query[*protocol.ItemPage](ctx, "items.list", protocol.ListItemsRequest{
				SessionKey: question.SessionKey, RunID: leaf.Run.ParentRunID, IncludeChildren: new(true),
			})
			if err != nil {
				t.Fatal(err)
			}
			var spawned, asked bool
			for _, item := range items.Data {
				switch item.RunID {
				case leaf.Run.ParentRunID:
					if item.ID == leaf.Run.SpawnedByItemID {
						spawned = len(item.Body.ChildIDs) == 1 && item.Body.ChildIDs[0] == leaf.Run.ID
					}
				case leaf.Run.ID:
					asked = asked || item.ID == question.ItemID
				default:
					t.Fatalf("branch included an item from Run %q", item.RunID)
				}
			}
			if !spawned || !asked || len(items.Runs) != 3 {
				t.Fatalf("reopened branch: spawning call=%t, question=%t, runs in tree=%d", spawned, asked, len(items.Runs))
			}
			if branch == runoutcome.Canceled {
				if _, err := api.command[*protocol.Cancellation](ctx, "runs.cancel", cancelRequest(t, api, leaf.Run.ParentRunID, "cancel the entire branch")); err != nil {
					t.Fatal(err)
				}
			} else {
				_, result, err := api.respondObserved(ctx, replyTo(question, "Yes"))
				if err != nil {
					t.Fatal(err)
				}
				awaitBoundary(t, result, "answering the grandchild")
			}
			for _, id := range []string{root.RunID, leaf.Run.ParentRunID, leaf.Run.ID} {
				expected := branch
				if id == root.RunID {
					expected = runoutcome.Completed
				}
				final := waitForProtocolRunTerminal(t, ctx, api, id)
				if final.Run.Outcome == nil || final.Run.Outcome.Kind != expected {
					data, _ := json.Marshal(final)
					t.Fatalf("Run %s should be %s: %s", id, expected, data)
				}
			}
			// CancelRun can complete before root maintenance. Export should
			// join that work as soon as the terminal Run is observable.
			archive, err := api.exportArchive(ctx, session.ID)
			if err != nil {
				t.Fatal(err)
			}
			results := archivedToolResults(t, archive)
			if len(results) != 1 || results[0].ID != "branch" || results[0].IsError != (branch == runoutcome.Canceled) {
				t.Fatalf("unexpected root Tool results after nested delegation: %+v", results)
			}
		})
	}
}

func TestExecutionLogFailureSettlesTheWholeTree(t *testing.T) {
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}
	refusal := registerRunEndRefusal(t)
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	_, api, _ := openProtocolRuntime(t, nestedQuestionModel())
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "lost execution writer",
	}})
	if err != nil {
		t.Fatal(err)
	}

	// Fail the writer after the grandchild is admitted, then hold the root's failure.
	execRuntimeSQL(t, home, `CREATE TRIGGER interrupt_log BEFORE INSERT ON execution_log
		WHEN (SELECT count(*) FROM runs) = 3
		BEGIN SELECT RAISE(ABORT, 'execution log write refused'); END`)
	refusal.install(t, home, "NEW.parent_run_id IS NULL AND NEW.ending IS NOT NULL")
	_, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "start nested work"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tree := func() []protocol.Run {
		t.Helper()
		page, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID, IncludeChildren: true})
		if err != nil || len(page.Data) != 3 {
			t.Fatalf("expected root, child and grandchild, got %+v, %v", page, err)
		}
		return page.Data
	}
	waitForSignal(t, refusal.refused, "SQLite's refusal of the root failure")
	for _, member := range tree() {
		if member.Status != protocol.RunStatusRunning || member.Outcome != nil {
			t.Errorf("Run %s escaped the refused tree settlement: %s, %+v", member.ID, member.Status, member.Outcome)
		}
		if member.ParentRunID != "" && spawningItem(t, ctx, api, member).State != protocol.ItemOpen {
			t.Errorf("the parent settled the call for %s before the tree committed", member.ID)
		}
	}
	refusal.drop(t, home)
	awaitBoundary(t, events, "tree after writer failure")
	for _, member := range tree() {
		if member.Outcome == nil || member.Outcome.Kind != runoutcome.Failed {
			t.Errorf("Run %s after writer failure: %s, %+v", member.ID, member.Status, member.Outcome)
		}
		if member.ParentRunID != "" && spawningItem(t, ctx, api, member).State == protocol.ItemOpen {
			t.Errorf("the parent still owes a result for %s", member.ID)
		}
	}
}

package main

import (
	"reflect"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
)

func TestGivenAnswersFitOnlyTheirOwnRequestsAfterReopening(t *testing.T) {
	const session = "ses_interrupt_review"
	const rootRun = "run_parent"
	directory := t.TempDir()
	decisions := func(condition string) conversation.InterruptDecisions {
		target := func(run, item string) conversation.ReviewTarget {
			return conversation.ReviewTarget{
				SessionKey: protocol.SessionKey{SessionID: session, HistoryID: "history_review"},
				RootRunID:  rootRun, RunID: run, ItemID: item, RequestID: "req_" + item, Condition: condition,
			}
		}
		return conversation.InterruptDecisions{
			{
				Interrupt: conversation.Question{ReviewTarget: target(rootRun, "item_question"), Fields: []question.Field{
					{Prompt: "Which checks?", Kind: question.Multi, Choices: []question.Choice{{Label: "Unit"}, {Label: "Load"}}, AllowCustom: true},
				}},
				Answer: conversation.QuestionAnswer{Values: []question.Value{{Chosen: []string{"Unit"}, Text: "as reviewed"}}},
			},
			{
				Interrupt: conversation.Approval{
					ReviewTarget: target("run_child", "item_approval"), Title: "Continue?", Risk: protocol.RiskHigh,
					Tool: &conversation.ToolCall{Origin: protocol.ToolMCP, Name: "verify", Status: conversation.ToolRunning},
				},
				Answer: conversation.ApprovalAnswer{Decision: protocol.DecisionDeny, Reason: "not now"},
			},
		}
	}
	given := decisions("observed-condition")
	command := retainedCommand()
	store := openPersistentWorkbench(t, directory)
	if err := store.StageAnswers(session, command, given); err != nil {
		t.Fatal(err)
	}
	if err := store.StageAnswers(session, retainedCommand(), given); err == nil {
		t.Fatal("other answers took the place of the ones that were sent")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	sent, found := openPersistentWorkbench(t, directory).PendingAnswers(session)
	if !found || sent.Command != command {
		t.Fatalf("recovered answers = %+v, %t, want command %+v", sent, found, command)
	}
	if recovered, asked := sent.Decisions(given.Interrupts()); !asked || !reflect.DeepEqual(recovered, given) {
		t.Fatalf("recovered decisions = %+v, %t, want %+v", recovered, asked, given)
	}
	if recovered, asked := sent.Decisions(decisions("later-condition").Interrupts()); asked {
		t.Fatalf("earlier answers were given to later requests: %+v", recovered)
	}
}

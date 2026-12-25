package main

import (
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
)

func TestPendingResumeRetainsEachDecisionAcrossReopen(t *testing.T) {
	const session = "ses_interrupt_review"
	const rootRun = "run_parent"
	const questionItem = "item_question"
	const approvalItem = "item_approval"
	directory := t.TempDir()
	store := openPersistentWorkbench(t, directory)
	target := func(run, item string) conversation.ReviewTarget {
		return conversation.ReviewTarget{SessionKey: protocol.SessionKey{SessionID: session, HistoryID: "history_review"}, RootRunID: rootRun, RunID: run, ItemID: item, RequestID: "req_" + item, Condition: "observed-review-condition"}
	}
	values := []question.Value{{Chosen: []string{"Unit"}, Text: "as reviewed"}}
	fields := []question.Field{{Prompt: "Which checks?", Kind: question.Multi, Choices: []question.Choice{{Label: "Unit"}, {Label: "Load"}}, AllowCustom: true}}
	pending := workbench.PendingResume{
		CommandID: mutation.NewCommandID(), RunID: rootRun, Replay: authoring.UnprotectedGuard(),
		Decisions: conversation.InterruptDecisions{
			{
				Interrupt: conversation.Question{ReviewTarget: target(rootRun, questionItem), Fields: fields},
				Answer:    conversation.QuestionAnswer{Values: values},
			},
			{
				Interrupt: conversation.Approval{
					ReviewTarget: target("run_child", approvalItem), Title: "Continue?",
					Tool:    &conversation.ToolCall{Origin: protocol.ToolMCP, Name: "verify", Status: conversation.ToolRunning},
					Reasons: []string{"externalTool"}, Risk: protocol.RiskHigh,
				},
				Answer: conversation.ApprovalAnswer{Decision: protocol.DecisionAllow},
			},
		},
	}
	if err := store.StagePendingResume(session, pending); err != nil {
		t.Fatal(err)
	}
	want := pending.Decisions.Clone()
	values[0].Chosen[0] = "edited after staging"
	fields[0].Choices[0].Label = "edited after staging"
	if err := store.StagePendingResume(session, pending); err == nil {
		t.Fatal("same command ID replaced a staged decision")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	restored, ok := openPersistentWorkbench(t, directory).PendingResume(session)
	if !ok || len(restored.Decisions) != 2 {
		t.Fatal("reopen lost the mixed review")
	}
	if asked, ok := restored.Decisions[0].Interrupt.(conversation.Question); !ok || asked.Fields[0].Choices[0].Label != "Unit" {
		t.Fatalf("recovered question = %+v", asked)
	}
	if prompt, ok := restored.Decisions[1].Interrupt.(conversation.Approval); !ok || len(prompt.Reasons) != 1 || prompt.Reasons[0] != "externalTool" || prompt.Risk != protocol.RiskHigh {
		t.Fatalf("recovered approval = %+v", prompt)
	}
	command := restored.Command()
	if command.CommandID != pending.CommandID || !command.Decisions.Equal(want) {
		t.Fatalf("recovered command = %+v, want %+v", command, want)
	}
	command.Decisions[0].Answer.(conversation.QuestionAnswer).Values[0].Chosen[0] = "edited after reading"
	if !restored.Command().Decisions.Equal(want) {
		t.Fatal("editing the projected command changed the original review")
	}
}

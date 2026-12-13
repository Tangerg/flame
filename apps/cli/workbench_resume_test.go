package main

import (
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestPendingResumeRetainsEachDecisionAcrossReopen(t *testing.T) {
	const session = "ses_interrupt_review"
	const rootRun = "run_parent"
	const questionItem = "item_question"
	const approvalItem = "item_approval"
	directory := t.TempDir()
	store := openPersistentWorkbench(t, directory)
	values := [][]string{{"as reviewed"}}
	fields := []conversation.QuestionField{{Prompt: "Notes", Kind: conversation.QuestionText}}
	pending := workbench.PendingResume{
		CommandID: mutation.NewCommandID(), RunID: rootRun, Replay: authoring.UnprotectedGuard(),
		Decisions: conversation.InterruptDecisions{
			{
				Interrupt: conversation.Question{RunID: rootRun, ItemID: questionItem, Title: "How?", Fields: fields},
				Answer:    conversation.QuestionAnswer{Values: values},
			},
			{
				Interrupt: conversation.Approval{
					RunID: "run_child", ItemID: approvalItem, Title: "Continue?",
					Tool:  &conversation.ToolCall{Name: "verify", Status: conversation.ToolRunning},
					Cause: protocol.ApprovalCauseExternalTool, Risk: protocol.ApprovalRiskHigh,
				},
				Answer: conversation.ApprovalAnswer{Decision: protocol.ApprovalApprove},
			},
		},
	}
	if err := store.StagePendingResume(session, pending); err != nil {
		t.Fatal(err)
	}
	values[0][0] = "edited after staging"
	fields[0].Prompt = "edited after staging"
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
	if question, ok := restored.Decisions[0].Interrupt.(conversation.Question); !ok || question.Fields[0].Prompt != "Notes" {
		t.Fatalf("recovered question = %+v", question)
	}
	if prompt, ok := restored.Decisions[1].Interrupt.(conversation.Approval); !ok || prompt.Cause != protocol.ApprovalCauseExternalTool || prompt.Risk != protocol.ApprovalRiskHigh {
		t.Fatalf("recovered approval = %+v", prompt)
	}
	want := conversation.ResumeRun{
		CommandID: pending.CommandID, RunID: rootRun,
		Answers: []conversation.InterruptAnswer{
			{ItemID: questionItem, Answer: conversation.QuestionAnswer{Values: [][]string{{"as reviewed"}}}},
			{ItemID: approvalItem, Answer: conversation.ApprovalAnswer{Decision: protocol.ApprovalApprove}},
		},
	}
	command := restored.Command()
	if !command.Equal(want) {
		t.Fatalf("recovered command = %+v, want %+v", command, want)
	}
	command.Answers[0].Answer.(conversation.QuestionAnswer).Values[0][0] = "edited after reading"
	if !restored.Command().Equal(want) {
		t.Fatal("editing the projected command changed the original review")
	}
}

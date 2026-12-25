package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

// A skill learned from three complex Runs waits for the user's approval. A fork
// of its Session and a restart do not change what the user is asked.
func TestLearnedSkillWaitsForItsApproval(t *testing.T) {
	const task = "Read the fixture eight times and finish."
	var miningCalls atomic.Int32
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			if strings.HasPrefix(request.Messages[0].Text(), "Decide whether an agent conversation shows a reusable skill") {
				miningCalls.Add(1)
				return completedTextResponse("---\nname: verify-workspace\ndescription: Verify Go changes in this workspace.\n---\nRun go test ./... after changing Go code."), nil
			}
			return completedTextResponse("Workspace checked"), nil
		}
		lastUser := 0
		for i, message := range request.Messages {
			if message.Role == chat.RoleUser && message.Text() == task {
				lastUser = i
			}
		}
		for _, message := range request.Messages[lastUser:] {
			for _, part := range message.Parts {
				if part.ToolResult != nil && part.ToolResult.Name == "read" {
					return completedTextResponse("Read complete"), nil
				}
			}
		}
		parts := make([]chat.Part, 8)
		for i := range parts {
			parts[i] = chat.NewToolCallPart(chat.ToolCall{ID: fmt.Sprintf("read-%d", i), Name: "read", Arguments: `{"path":"fixture.txt"}`})
		}
		message := chat.NewAssistantMessage(parts...)
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	cfg.approvalMode = approval.ModeYolo
	if err := os.WriteFile(filepath.Join(cfg.defaultWorkspacePath, "fixture.txt"), []byte("read-only fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, cfg)
	r.startWorkers()
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "skills"))
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Learning lifecycle"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	target := testWorkspaceID(t, r.api, cfg.defaultWorkspacePath)
	proposed := watchPluginData(r, installed.source("skills-provider"))
	for index := range 3 {
		runID := r.runText(session.ID, task, fixtureCommandKey(fmt.Sprintf("learning-run-%d", index)))
		completed := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
		if completed.Outcome == nil || completed.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("run did not complete: %+v", completed)
		}
	}
	proposed()
	proposals := r.must(delivery.SkillsProposalsList, protocol.ListSkillProposalsRequest{WorkspaceID: target, Status: protocol.ProposalOpen}, "").(*protocol.Page[protocol.SkillProposal]).Data
	if len(proposals) != 1 || proposals[0].Origin != protocol.SkillProposalOriginMined || proposals[0].SourceSessionID != session.ID || proposals[0].Scope != protocol.SkillProposalScopeUser || proposals[0].Revises {
		t.Fatalf("learning proposal = %+v", proposals)
	}
	if calls := miningCalls.Load(); calls != 1 {
		t.Fatalf("three complex Runs earned %d attempts, want 1", calls)
	}
	path := filepath.Join(cfg.skillsUserDir, "verify-workspace", "SKILL.md")
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unapproved skill was published: %v", err)
	}
	proposal := proposals[0]
	r.must(delivery.Name("history.fork"), protocol.Confirmation{Preview: reviewFork(t, r.Endpoint(), session.ID, "", "Fork holding the same review", false).Preview}, fixtureCommandKey("fork-review"))
	r = reopenPluginRuntime(t, r, &cfg)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	again := r.must(delivery.SkillsProposalsList, protocol.ListSkillProposalsRequest{WorkspaceID: target, Status: protocol.ProposalOpen}, "").(*protocol.Page[protocol.SkillProposal]).Data
	if len(again) != 1 || again[0] != proposal {
		t.Fatalf("fork/restart changed original proposal: %+v", again)
	}
	r.must(delivery.SkillsReview, reviewSkill(proposal, protocol.SkillApprove), fixtureCommandKey("approve-learning"))
	content, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(content), "Run go test ./...") {
		t.Fatalf("approved skill = %s, %v", content, err)
	}
}

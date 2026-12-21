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
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestCompletedRunsUseSelectedSkillLearningAndHumanPublication(t *testing.T) {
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
			if message.Role == chat.RoleUser && message.Text() == "Read the fixture eight times and finish." {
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
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "skills"))
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Learning lifecycle"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	target := testWorkspaceID(t, r.api, cfg.defaultWorkspacePath)
	run := func(index int) {
		t.Helper()
		runID := r.runText(session.ID, "Read the fixture eight times and finish.", fixtureCommandKey(fmt.Sprintf("learning-run-%d", index)))
		completed := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
		if completed.Outcome == nil || completed.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("run did not complete: %+v", completed)
		}
	}
	for i := range 2 {
		run(i)
	}
	if proposals := r.must(delivery.SkillsProposalsList, protocol.ListSkillProposalsRequest{WorkspaceID: target, Status: protocol.ProposalOpen}, "").(*protocol.Page[protocol.SkillProposal]).Data; len(proposals) != 0 || miningCalls.Load() != 0 {
		t.Fatal("learning cadence was bypassed")
	}
	run(2)
	proposals := r.must(delivery.SkillsProposalsList, protocol.ListSkillProposalsRequest{WorkspaceID: target, Status: protocol.ProposalOpen}, "").(*protocol.Page[protocol.SkillProposal]).Data
	if len(proposals) != 1 || proposals[0].Origin != protocol.SkillProposalOriginMined || proposals[0].SourceSessionID != session.ID || proposals[0].Scope != protocol.SkillProposalScopeUser || proposals[0].Revises {
		t.Fatalf("learning proposal = %+v", proposals)
	}
	path := filepath.Join(cfg.skillsUserDir, "verify-workspace", "SKILL.md")
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unapproved skill was published: %v", err)
	}
	proposal := proposals[0]
	mine, err := skilllearning.MineMethod()
	if err != nil {
		t.Fatal(err)
	}
	original, found, err := cfg.stores.PluginCommands.Get(t.Context(), proposal.ID)
	if err != nil || !found || original.Snapshot().Method != mine.Method().Name() || original.Snapshot().Provider.InstallationID.String() != installed.ID {
		t.Fatalf("mined review not bound directly to its mining command: %+v %v", original, err)
	}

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
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable-learning"))
	for i := range 3 {
		run(i + 3)
	}
	if miningCalls.Load() != 1 {
		t.Fatalf("disabled backend performed mining: %d", miningCalls.Load())
	}
}

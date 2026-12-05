package bootstrap

import (
	"context"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	skillspec "github.com/Tangerg/scope/skills"
)

func TestInstalledSkillLearningUsesAdmittedSkillDocuments(t *testing.T) {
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
	for _, name := range []string{"valid", "missing"} {
		t.Run(name, func(t *testing.T) {
			cfg := testRuntimeConfig(t)
			path := filepath.Join(cfg.skillsUserDir, "run-tests", skillspec.SkillFile)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
				t.Fatal(err)
			}
			reference := filepath.Join(filepath.Dir(path), "references", "ci.md")
			if err := os.MkdirAll(filepath.Dir(reference), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(reference, []byte(referenceContents), 0o600); err != nil {
				t.Fatal(err)
			}
			if name == "missing" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(cfg.defaultWorkspacePath, "fixture.txt"), []byte("test command input"), 0600); err != nil {
				t.Fatal(err)
			}
			model := &skillRevisionModel{}
			client, err := chatclient.New(model)
			if err != nil {
				t.Fatal(err)
			}
			cfg.modelProviders = testChatResolver(client)
			cfg.approvalMode = approval.ModeYolo
			r := poMCPOpen(t, cfg)
			installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "skills"))
			waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
			ctx := protocolLifecycleContext(t.Context())
			session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Learn a Skill revision"}, "session").(*protocol.Session)
			run := func() {
				t.Helper()
				started, events, err := r.api.StartRun(ctx, protocol.StartRunRequest{
					SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Read the test fixture."}},
				})
				if err != nil {
					t.Fatal(err)
				}
				waitForRunEvents(t, collectRunEvents(events), "learn from the committed Run")
				finished, err := r.api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
				if err != nil || finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
					t.Fatalf("Run did not complete: %+v, %v", finished, err)
				}
			}
			for range 3 {
				run()
			}
			target := protocol.WorkspaceRef{Path: cfg.defaultWorkspacePath}
			proposals := r.must(delivery.SkillsProposalsList, protocol.WorkspaceQuery{Workspace: target}, "").(*protocol.Page[protocol.SkillProposal]).Data
			if name == "missing" {
				if model.calls != 1 {
					t.Fatalf("unavailable document reached revision generation: %d model calls", model.calls)
				}
				if len(proposals) != 0 {
					t.Fatalf("unavailable document produced revision proposals: %+v", proposals)
				}
				return
			}
			if model.calls != 2 {
				t.Fatalf("valid document did not reach revision generation: %d model calls", model.calls)
			}
			if len(proposals) != 1 || !proposals[0].Revises || proposals[0].Origin != protocol.SkillProposalOriginMined {
				t.Fatalf("mined revision = %+v", proposals)
			}
			current := r.must(delivery.SkillsDiscoveredGet, protocol.SkillDetailRequest{Workspace: target, Name: "run-tests"}, "").(*protocol.SkillDetail)
			if !strings.Contains(current.Instructions, "Use the current test command.") {
				t.Fatalf("mining changed active document before approval: %+v", current)
			}
			proposal := proposals[0]
			r.must(delivery.SkillsProposalsApprove, protocol.SkillProposalRef{Workspace: target, Scope: proposal.Scope, Name: proposal.Name, Revision: proposal.Revision}, "approve")
			current = r.must(delivery.SkillsDiscoveredGet, protocol.SkillDetailRequest{Workspace: target, Name: "run-tests"}, "").(*protocol.SkillDetail)
			if !strings.Contains(current.Instructions, "Run go test ./...") {
				t.Fatalf("approved revision = %+v", current)
			}
			managed := r.must(delivery.SkillsLibraryList, struct{}{}, "").(*protocol.Page[protocol.ManagedSkill]).Data
			if len(managed) != 1 || managed[0].Name != proposal.Name || managed[0].Lifecycle != protocol.SkillLifecycleActive {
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
			r.must(delivery.SkillsLibraryArchive, protocol.SkillNameRequest{Name: proposal.Name}, "archive-revised")
			r.must(delivery.SkillsLibraryRestore, protocol.SkillNameRequest{Name: proposal.Name}, "restore-revised")
			r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-learning")
			run()
			if model.calls != 2 {
				t.Fatalf("disabled plugin made new model calls: %d", model.calls)
			}

		})
	}
}

type skillRevisionModel struct{ calls int }

func (s *skillRevisionModel) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	if len(request.Tools) != 0 {
		last := 0
		for index, message := range request.Messages {
			if message.Role == chat.RoleUser && message.Text() == "Read the test fixture." {
				last = index
			}
		}
		for _, message := range request.Messages[last:] {
			for _, part := range message.Parts {
				if part.ToolResult != nil && part.ToolResult.Name == "read" {
					return completedTextResponse("Read complete"), nil
				}
			}
		}
		return maintenanceReadBatch(""), nil
	}
	s.calls++
	text := "REVISE: run-tests"
	if s.calls == 2 {
		text = "---\nname: run-tests\ndescription: Run the project tests.\n---\nRun go test ./... with the current workspace."
	}
	message := chat.NewAssistantMessage(chat.NewTextPart(text))
	return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonStop}, nil)
}

func (s *skillRevisionModel) Stream(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return testsupport.StreamResponse(s.Call(ctx, request))
}

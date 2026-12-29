package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skilldocument"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestSkillReviewStaysWithItsOriginalProvider(t *testing.T) {
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("done"), nil
		}
		const name = string(builtin.ProposeSkill)
		if result := toolResultNamed(request, name); result != nil {
			text, ok := result.Output.Text()
			var ref struct {
				Revision string `json:"revision"`
			}
			if !ok || result.IsError || json.Unmarshal([]byte(text), &ref) != nil || ref.Revision == "" {
				return nil, fmt.Errorf("proposal returned no review reference: %s", text)
			}
			return completedTextResponse("proposed"), nil
		}
		for _, message := range request.Messages {
			if input, ok := strings.CutPrefix(message.Text(), "Propose this skill: "); message.Role == chat.RoleUser && ok {
				call := chat.ToolCall{ID: "proposal", Name: name, Arguments: input}
				return toolCallResponse(deferredToolCall(request, "discover", call)), nil
			}
		}
		return nil, errors.New("missing skill request")
	})
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = scriptedProviders{model: model}
	cfg.approvalMode = approval.ModeYolo
	r := poMCPOpen(t, cfg)
	source := filepath.Join(firstPartyPackages, "skills")
	installed := poMCPActivate(r, source)
	r.awaitBackend(installed.ID, protocol.BackendRunning)
	query := protocol.ListSkillProposalsRequest{WorkspaceID: testWorkspaceID(t, r.api, cfg.defaultWorkspacePath), Status: protocol.ProposalOpen}
	submit := func(key, name, instructions string) protocol.SkillProposal {
		t.Helper()
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: query.WorkspaceID, Title: key}}, fixtureCommandKey("session-"+key)).(*protocol.SessionInfo)
		input := generatedJSON(t, map[string]string{"scope": "user", "name": name, "description": "Review changes", "instructions": instructions})
		runID := r.runText(session.ID, "Propose this skill: "+input.String(), key)
		finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
		if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("proposal Run did not complete: %+v", finished.Outcome)
		}
		rows := r.must(delivery.SkillsProposalsList, query, "").(*protocol.Page[protocol.SkillProposal])
		for _, proposal := range rows.Data {
			if proposal.SourceSessionID == session.ID && proposal.Name == name && proposal.Instructions == instructions && proposal.Scope == protocol.SkillProposalScopeUser {
				return proposal
			}
		}
		t.Fatalf("missing proposal for %s: %+v", session.ID, rows.Data)
		return protocol.SkillProposal{}
	}
	stale := submit(fixtureCommandKey("initial"), "review", "Inspect the important invariants.")
	const revised = "Read the revised invariants before publication."
	current := submit(fixtureCommandKey("replacement"), stale.Name, revised)
	r.mustFail(delivery.SkillsReview, reviewSkill(stale, protocol.SkillApprove), fixtureCommandKey("approve-stale"), protocol.ErrProposalChanged)

	wrong := reviewSkill(current, protocol.SkillApprove)
	wrong.Digest = protocol.ContentDigest([]byte(stale.Instructions))
	r.mustFail(delivery.SkillsReview, wrong, fixtureCommandKey("wrong-approval-digest"), protocol.ErrProposalChanged)
	published := r.must(delivery.SkillsReview, reviewSkill(current, protocol.SkillApprove), fixtureCommandKey("approve-current")).(*protocol.Publication)
	if published.Decision != protocol.PublicationApproved || published.State != protocol.PublicationPublished || published.Problem != nil {
		t.Fatalf("skill publication = %+v", published)
	}
	approved := r.must(delivery.SkillsProposalsList, protocol.ListSkillProposalsRequest{WorkspaceID: query.WorkspaceID, Status: protocol.ProposalApproved}, "").(*protocol.Page[protocol.SkillProposal]).Data
	if len(approved) != 1 || approved[0].ID != current.ID || approved[0].Version != published.Version || approved[0].Version == current.Version {
		t.Fatalf("approval not projected from original command: %+v", approved)
	}
	detail := skillDetailQuery(r, query.WorkspaceID, current.Name)
	target := skillMoveQuery(r, current.Name, protocol.SkillArchived)
	r.must(delivery.SkillsSetState, target, fixtureCommandKey("archive"))
	r.mustFail(delivery.SkillsSetState, target, fixtureCommandKey("stale-archive"), protocol.ErrSourceChanged)
	r.mustFail(delivery.SkillsDiscoveredGet, detail, "", protocol.ErrSourceChanged)
	archived := r.must(delivery.SkillsLibraryList, protocol.ListManagedSkillsRequest{}, "").(*protocol.Page[protocol.ManagedSkill])
	if !slices.ContainsFunc(archived.Data, func(item protocol.ManagedSkill) bool {
		return item.Name == current.Name && item.State == protocol.SkillArchived
	}) {
		t.Fatal("the library lost the archived Skill")
	}
	r.must(delivery.SkillsSetState, skillMoveQuery(r, current.Name, protocol.SkillActive), fixtureCommandKey("restore"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.awaitBackend(installed.ID, protocol.BackendRunning)
	if got := r.must(delivery.SkillsDiscoveredGet, detail, "").(*protocol.SkillDetail); !strings.Contains(got.Instructions, revised) {
		t.Fatalf("restored the wrong Skill revision: %+v", got)
	}

	outstanding := submit(fixtureCommandKey("pending"), "pending", revised)
	other := r.installAndInspect(source, fixtureCommandKey("install-alternative"))
	r.must(delivery.PluginsSetEnablement, r.enablement(other.ID, true), fixtureCommandKey("enable-alternative"))
	r.must(delivery.BindingsChoose, r.choose(skillprovider.Reference, other.ID, "skills-provider"), fixtureCommandKey("select-alternative"))
	r.awaitBackend(other.ID, protocol.BackendRunning)
	const alternative = "Only the replacement provider owns these instructions."
	replacement := submit(fixtureCommandKey("other-decision"), outstanding.Name, alternative)
	originals := r.must(delivery.SkillsProposalsList, query, "").(*protocol.Page[protocol.SkillProposal])
	if len(originals.Data) != 2 || replacement == outstanding {
		t.Fatalf("source switch merged independent proposals: %+v", originals)
	}

	if len(installed.Details.Components) != 1 {
		t.Fatalf("Skills admission: %+v", installed.Selected)
	}
	component := installed.Details.Components[0]
	resource := protocol.PluginAssetRequest{
		ReleaseID:   selectedRelease(installed.PluginInstallation),
		ComponentID: component.ID, Path: component.Entry,
	}
	r.requireComponentModule(resource)
	if component.ContributionID != "" || component.Scope != "client" {
		t.Fatal("the independent Skills view requires a live backend")
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
	r.mustFail(delivery.SkillsReview, reviewSkill(outstanding, protocol.SkillApprove), "approve-disabled-source", protocol.ErrPluginUnavailable)
	before := r.must(delivery.SkillsLibraryList, protocol.ListManagedSkillsRequest{}, "")
	pending := r.must(delivery.SkillsProposalsList, query, "")
	r.must(delivery.PluginsUninstall, r.retiredInstallation(installed.ID), fixtureCommandKey("uninstall"))
	r.mustFail(delivery.SkillsReview, reviewSkill(outstanding, protocol.SkillApprove), "approve-uninstalled-source", protocol.ErrProposalChanged)
	if after := r.must(delivery.SkillsLibraryList, protocol.ListManagedSkillsRequest{}, ""); !reflect.DeepEqual(before, after) {
		t.Fatal("uninstall advanced the Skill library")
	}
	if proposals := r.must(delivery.SkillsProposalsList, query, ""); !reflect.DeepEqual(proposals, pending) {
		t.Fatal("uninstall changed the pending proposal")
	}
	r.must(delivery.SkillsReview, reviewSkill(replacement, protocol.SkillApprove), fixtureCommandKey("approve-other"))
	activeBytes, err := os.ReadFile(filepath.Join(cfg.skillsUserDir, replacement.Name, "SKILL.md"))
	if err != nil || !strings.Contains(string(activeBytes), alternative) {
		t.Fatalf("replacement did not publish its own input: %s, %v", activeBytes, err)
	}
}

func reviewSkill(p protocol.SkillProposal, decision protocol.SkillDecision) protocol.ReviewSkillRequest {
	return protocol.ReviewSkillRequest{WorkspaceID: p.WorkspaceID, ProposalID: p.ID, Version: p.Version, Author: p.Author, Digest: p.Digest, Decision: decision}
}

func skillDetailQuery(r *poMCPRuntime, workspaceID, name string) protocol.SkillDetailRequest {
	r.t.Helper()
	found := r.must(delivery.SkillsDiscoveredList, protocol.DiscoverSkillsRequest{WorkspaceID: workspaceID}, "").(*protocol.Discovered)
	for _, skill := range found.Data {
		if skill.Name == name {
			return protocol.SkillDetailRequest{WorkspaceID: workspaceID, SkillID: skill.ID, Version: skill.Version}
		}
	}
	r.t.Fatalf("missing Skill %s in %+v", name, found)
	return protocol.SkillDetailRequest{}
}

func skillMoveQuery(r *poMCPRuntime, name string, to protocol.SkillState) protocol.SetSkillStateRequest {
	r.t.Helper()
	found := r.must(delivery.SkillsLibraryList, protocol.ListManagedSkillsRequest{}, "").(*protocol.Page[protocol.ManagedSkill])
	for _, skill := range found.Data {
		if skill.Name == name {
			return protocol.SetSkillStateRequest{SkillID: skill.ID, Version: skill.Version, State: to}
		}
	}
	r.t.Fatalf("missing managed Skill %s in %+v", name, found)
	return protocol.SetSkillStateRequest{}
}

func TestRepositoryProposalStaysWithTheOriginalProject(t *testing.T) {
	f := openCallingRuntime(t, approval.ModeYolo, chat.ToolCall{
		Name:      string(builtin.ProposeSkill),
		Arguments: `{"scope":"repository","name":"verify","description":"Project review checklist.","instructions":"Only for the original project."}`,
	})
	installed := poMCPActivate(f.poMCPRuntime, filepath.Join(firstPartyPackages, "skills"))
	f.awaitBackend(installed.ID, protocol.BackendRunning)
	run := f.start()
	if out := run.end(); out.Kind != runoutcome.Completed {
		t.Fatal(out)
	}
	pending := func(id string) []protocol.SkillProposal {
		return f.must(delivery.SkillsProposalsList, protocol.ListSkillProposalsRequest{WorkspaceID: id, Status: protocol.ProposalOpen}, "").(*protocol.Page[protocol.SkillProposal]).Data
	}
	root := f.workspace()
	id := testWorkspaceID(t, f.api, root)
	original := pending(id)
	if len(original) != 1 {
		t.Fatalf("expected one project proposal, got %d", len(original))
	}
	moved := filepath.Join(t.TempDir(), "original")
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	next := testWorkspaceID(t, f.api, root)
	f.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: next, Title: "New project"}}, fixtureCommandKey("new-project"))
	if current := pending(next); len(current) != 0 {
		t.Errorf("a new project inherited %d reviews", len(current))
	}
	wrong := reviewSkill(original[0], protocol.SkillApprove)
	wrong.WorkspaceID = next
	f.mustFail(delivery.SkillsReview, wrong, fixtureCommandKey("different-project"), protocol.ErrProposalChanged)
	path := filepath.Join(skilldocument.RepositoryDirectory(root), "verify", "SKILL.md")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected publication in the new project: %v", err)
	}
	if err := os.Rename(root, filepath.Join(t.TempDir(), "other")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved, root); err != nil {
		t.Fatal(err)
	}
	f.must(delivery.SkillsReview, reviewSkill(original[0], protocol.SkillApprove), fixtureCommandKey("original-project"))
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "Only for the original project.") {
		t.Fatalf("published skill = %q, %v", data, err)
	}
}

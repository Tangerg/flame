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
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestSkillReviewStaysWithItsOriginalProvider(t *testing.T) {
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("done"), nil
		}
		const name = string(builtin.ProposeSkill)
		if result := toolResultNamed(request, name); result != nil {
			text, ok := result.Output.Text()
			var ref protocol.SkillProposalRef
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
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	cfg.approvalMode = approval.ModeYolo
	r := poMCPOpen(t, cfg)
	source := filepath.Join(firstPartyPackages, "skills")
	installed := poMCPActivate(r, source)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
	query := protocol.WorkspaceQuery{Workspace: protocol.WorkspaceRef{Path: cfg.defaultWorkspacePath}}
	submit := func(key, name, instructions string) protocol.SkillProposalRef {
		t.Helper()
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{WorkspaceID: testWorkspaceID(t, r.api, query.Workspace.Path), Title: key}, "session-"+key).(*protocol.SessionInfo)
		input := generatedJSON(t, map[string]string{"scope": "user", "name": name, "description": "Review changes", "instructions": instructions})
		runID := r.runText(session.ID, "Propose this skill: "+input.String(), key)
		finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
		if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("proposal Run did not complete: %+v", finished.Outcome)
		}
		rows := r.must(delivery.SkillsProposalsList, query, "").(*protocol.List[protocol.SkillProposal])
		for _, proposal := range rows.Data {
			if proposal.SourceSession == session.ID && proposal.Name == name && proposal.Instructions == instructions && proposal.Scope == protocol.SkillProposalScopeUser {
				return protocol.SkillProposalRef{Workspace: query.Workspace, Scope: proposal.Scope, Name: proposal.Name, Revision: proposal.Revision}
			}
		}
		t.Fatalf("missing proposal for %s: %+v", session.ID, rows.Data)
		return protocol.SkillProposalRef{}
	}
	stale := submit("initial", "review", "Inspect the important invariants.")
	const revised = "Read the revised invariants before publication."
	current := submit("replacement", stale.Name, revised)
	r.mustFail(delivery.SkillsProposalsApprove, stale, "approve-stale", protocol.ErrRevisionConflict)
	r.must(delivery.SkillsProposalsApprove, current, "approve-current")
	detail := protocol.SkillDetailRequest{Workspace: query.Workspace, Name: current.Name}
	target := protocol.SkillNameRequest{Name: current.Name}
	r.must(delivery.SkillsLibraryArchive, target, "archive")
	r.mustFail(delivery.SkillsDiscoveredGet, detail, "", protocol.ErrSkillNotFound)
	archived := r.must(delivery.SkillsLibraryList, struct{}{}, "").(*protocol.List[protocol.ManagedSkill])
	if !slices.ContainsFunc(archived.Data, func(item protocol.ManagedSkill) bool {
		return item.Name == current.Name && item.Lifecycle == protocol.SkillLifecycleArchived
	}) {
		t.Fatal("the library lost the archived Skill")
	}
	r.must(delivery.SkillsLibraryRestore, target, "restore")
	r = reopenPluginRuntime(t, r, &cfg)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
	if got := r.must(delivery.SkillsDiscoveredGet, detail, "").(*protocol.SkillDetail); !strings.Contains(got.Instructions, revised) {
		t.Fatalf("restored the wrong Skill revision: %+v", got)
	}

	outstanding := submit("pending", "pending", revised)
	other := r.installAndInspect(source, "install-alternative")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: other.ID, Enabled: true}, "enable-alternative")
	r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{Role: skilllearning.Reference, InstallationID: other.ID, Contribution: "skill-learning"}, "select-alternative")
	waitCallContributorState(t, r, other.ID, protocol.MCPServerConnected)
	const alternative = "Only the replacement provider owns these instructions."
	replacement := submit("other-decision", outstanding.Name, alternative)
	originals := r.must(delivery.SkillsProposalsList, query, "").(*protocol.List[protocol.SkillProposal])
	if len(originals.Data) != 2 || replacement == outstanding {
		t.Fatalf("source switch merged independent proposals: %+v", originals)
	}

	r.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{
		InstallationID: installed.ID, Digest: installed.Selected.Digest,
		ServerChanges: map[string]protocol.PluginComponentChange{"skills": protocol.PluginComponentDisable},
	}, "disable-backend")
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerDisabled)
	if len(installed.Selected.Components) != 1 || len(installed.Selected.Diagnostics) != 0 {
		t.Fatalf("Skills admission: %+v", installed.Selected)
	}
	component := installed.Selected.Components[0]
	resource := protocol.ReadPluginResourceRequest{
		PluginReleaseRef: protocol.PluginReleaseRef{InstallationID: installed.ID, Digest: installed.Selected.Digest},
		ComponentID:      component.ID, Path: component.Entry,
	}
	if view := r.must(delivery.PluginsReadResource, resource, "").(*protocol.PluginResource); view.Body == "" || component.Contribution != "" || component.Scope != "client" {
		t.Fatal("the independent Skills view requires a live backend")
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID}, "disable")
	r.mustFail(delivery.SkillsProposalsApprove, outstanding, "approve-disabled-source", protocol.ErrPluginUnavailable)
	before := r.must(delivery.SkillsLibraryList, struct{}{}, "")
	pending := r.must(delivery.SkillsProposalsList, query, "")
	r.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: installed.ID}, "uninstall")
	r.mustFail(delivery.SkillsProposalsApprove, outstanding, "approve-uninstalled-source", protocol.ErrPluginUnavailable)
	if after := r.must(delivery.SkillsLibraryList, struct{}{}, ""); !reflect.DeepEqual(before, after) {
		t.Fatal("uninstall advanced the Skill library")
	}
	if proposals := r.must(delivery.SkillsProposalsList, query, ""); !reflect.DeepEqual(proposals, pending) {
		t.Fatal("uninstall changed the pending proposal")
	}
	r.must(delivery.SkillsProposalsApprove, replacement, "approve-other")
	activeBytes, err := os.ReadFile(filepath.Join(cfg.skillsUserDir, replacement.Name, "SKILL.md"))
	if err != nil || !strings.Contains(string(activeBytes), alternative) {
		t.Fatalf("replacement did not publish its own input: %s, %v", activeBytes, err)
	}
}

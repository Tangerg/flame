package bootstrap

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestTrajectoryWithdrawalPreservesHistoryAndSessionEdits(t *testing.T) {
	cfg := testRuntimeConfig(t)
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		for _, message := range request.Messages {
			if message.Role == chat.RoleTool || message.Role == chat.RoleUser && strings.Contains(message.Text(), "inspect child") {
				return completedTextResponse("Observed response"), nil
			}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{ID: "delegate_inspection", Name: "delegate_task", Arguments: `{"summary":"Inspection","instructions":"inspect child"}`}))
		return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, &chat.ResponseMetadata{Model: "claude-test"})
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "trajectory"))
	if !slices.ContainsFunc(installed.Selected.Components, func(c protocol.PluginClientComponent) bool {
		return c.ID == "rename-session" && c.Scope == extension.ComponentScopeSession && c.Placement == extension.ComponentPlacementSessionAction && c.Export == "RenameSession"
	}) {
		t.Fatal("trajectory has no session rename action")
	}
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Inspection", Workspace: &protocol.WorkspaceRef{Path: cfg.defaultWorkspacePath}}, "session").(*protocol.Session)
	meta := protocol.RequestMeta{
		ProtocolVersion:    new(protocol.Version),
		ClientCapabilities: &protocol.ClientCapabilities{Features: map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}}},
	}
	started, events, err := r.api.StartRun(delivery.WithRequestMeta(t.Context(), meta), protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Record an observation."}}})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "view source observations")
	read := protocol.ListSessionTrajectoryRequest{SessionID: session.ID}
	page := r.must(delivery.SessionsTrajectory, read, "").(*protocol.Page[protocol.TrajectoryEntry])
	var models, runs, items int
	for _, entry := range page.Data {
		switch entry.Type {
		case protocol.TrajectoryEntryRun:
			runs++
		case protocol.TrajectoryEntryModel:
			models++
		case protocol.TrajectoryEntryItem:
			items++
		}
	}
	if models == 0 || runs == 0 || items == 0 {
		t.Fatalf("trajectory fixture lacks provider facts: %+v", page.Data)
	}
	descendants := read
	descendants.IncludeDescendants = true
	descendants.Limit = new(1)
	r.mustFail(delivery.SessionsTrajectory, descendants, "", protocol.ErrCapabilityNotNeg)
	options := protocol.CallMetadata{RequestMeta: meta}
	childObserved := false
	for {
		result := r.Endpoint().Invoke(t.Context(), delivery.SessionsTrajectory, descendants, options)
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
		observed := result.Value.(*protocol.Page[protocol.TrajectoryEntry])
		if len(observed.Data) != 1 {
			t.Fatal("canonical trajectory did not preserve the requested page bound")
		}
		if entry := observed.Data[0]; entry.Run != nil && entry.Run.ParentRunID == started.RunID {
			childObserved = true
		}
		if observed.NextCursor == "" {
			break
		}
		if descendants.Cursor == "" {
			changedScope := descendants
			changedScope.IncludeDescendants = false
			changedScope.Cursor = observed.NextCursor
			result := r.Endpoint().Invoke(t.Context(), delivery.SessionsTrajectory, changedScope, options)
			if !errors.Is(result.Failure, protocol.ErrInvalidParams) {
				t.Fatalf("cursor scope: %v", result.Failure)
			}
		}
		descendants.Cursor = observed.NextCursor
	}
	if !childObserved {
		t.Fatal("descendant scope omitted the child Run evidence")
	}
	get := protocol.GetSessionRequest{SessionID: session.ID}
	current := r.must(delivery.SessionsGet, get, "").(*protocol.Session)
	rename := protocol.UpdateSessionRequest{SessionID: session.ID, ExpectedRevision: current.Revision, Title: new("Renamed")}
	saved := r.must(delivery.SessionsUpdate, rename, "rename").(*protocol.Session)
	if saved.Title != *rename.Title || saved.Revision != current.Revision+1 {
		t.Fatalf("session edit: %+v", saved)
	}
	r.mustFail(delivery.SessionsUpdate, rename, "conflict", protocol.ErrRevisionConflict)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable")
	r = reopenPluginRuntime(t, r, &cfg)
	if replay := r.must(delivery.SessionsUpdate, rename, "rename"); !reflect.DeepEqual(replay, saved) || !reflect.DeepEqual(r.must(delivery.SessionsGet, get, ""), saved) {
		t.Fatal("withdrawal and restart changed the edit or its receipt")
	}
	if got := r.must(delivery.SessionsTrajectory, read, "").(*protocol.Page[protocol.TrajectoryEntry]); !reflect.DeepEqual(got, page) {
		t.Fatal("disabling a rendering component changed retained trajectory evidence")
	}
}

func TestUsageComponentUsesCanonicalSummaryAndUninstallPreservesUsage(t *testing.T) {
	cfg := testRuntimeConfig(t)
	model := delegateRestartModel{chat.ModelFunc(func(context.Context, *chat.Request) (*chat.Response, error) {
		message := chat.NewAssistantMessage(chat.NewTextPart("Recorded zero usage"))
		return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonStop}, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{}})
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "usage"))
	read := protocol.UsageSummaryRequest{}
	if empty := r.must(delivery.UsageSummary, read, "").(*protocol.UsageSummary); empty.Runs != 0 {
		t.Fatalf("empty usage invented runs: %+v", empty)
	}
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Reported zero"}, "usage-session").(*protocol.Session)
	r.runText(session.ID, "Record zero usage.", "zero")
	read.SinceDays = new(7)
	recorded := r.must(delivery.UsageSummary, read, "").(*protocol.UsageSummary)
	if recorded.Runs != 1 || recorded.Sessions != 1 || recorded.Total.InputTokens != 0 || recorded.Total.CostUSD != nil {
		t.Fatalf("usage report differs from recorded zero/unpriced usage: %+v", recorded)
	}
	invalid := read
	invalid.SinceDays = new(0)
	r.mustFail(delivery.UsageSummary, invalid, "", protocol.ErrInvalidParams)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-usage")
	r.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: installed.ID}, "uninstall-usage")
	r = reopenPluginRuntime(t, r, &cfg)
	retained := *r.must(delivery.UsageSummary, read, "").(*protocol.UsageSummary)
	if retained.ObservedAt.Before(recorded.ObservedAt) || retained.Since == nil || !retained.Since.Equal(retained.ObservedAt.AddDate(0, 0, -*read.SinceDays)) {
		t.Fatalf("invalid observation range after restart: %+v", retained)
	}
	retained.ObservedAt, retained.Since = recorded.ObservedAt, recorded.Since
	if !reflect.DeepEqual(retained, *recorded) {
		t.Fatalf("uninstall changed accounting: before=%+v after=%+v", recorded, retained)
	}
}

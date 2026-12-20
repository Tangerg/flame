package bootstrap

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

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
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Inspection", WorkspaceID: testWorkspaceID(t, r.api, cfg.defaultWorkspacePath)}, "session").(*protocol.SessionInfo)
	meta := protocol.RequestMeta{
		ClientCapabilities: &protocol.ClientCapabilities{Features: map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}}},
	}
	started, events, err := r.api.startObserved(delivery.WithRequestMeta(t.Context(), meta), session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Record an observation."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "view source observations")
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
	current := r.must(delivery.SessionsGet, get, "").(*protocol.SessionInfo)
	rename := protocol.UpdateSessionRequest{SessionID: session.ID, Version: current.Version, Title: new("Renamed")}
	saved := r.must(delivery.SessionsUpdate, rename, "rename").(*protocol.Session)
	if saved.Title != *rename.Title || saved.Version == "" || saved.Version == current.Version {
		t.Fatalf("session edit: %+v", saved)
	}
	r.mustFail(delivery.SessionsUpdate, rename, "conflict", protocol.ErrRevisionConflict)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable")
	r = reopenPluginRuntime(t, r, &cfg)
	if replay := r.must(delivery.SessionsUpdate, rename, "rename"); !reflect.DeepEqual(replay, saved) || !reflect.DeepEqual(r.must(delivery.SessionsGet, get, "").(*protocol.SessionInfo).Session, *saved) {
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
	read := protocol.UsageReportRequest{}
	if empty := r.must(delivery.UsageReport, read, "").(*protocol.UsageReport); empty.Runs != 0 {
		t.Fatalf("empty usage invented runs: %+v", empty)
	}
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Reported zero"}, "usage-session").(*protocol.SessionInfo)
	r.runText(session.ID, "Record zero usage.", "zero")
	read.From = new(time.Now().UTC().AddDate(0, 0, -7))
	recorded := r.must(delivery.UsageReport, read, "").(*protocol.UsageReport)
	if recorded.Runs != 1 || recorded.Sessions != 1 || recorded.Totals.Tokens.Input != "0" || recorded.Totals.Coverage.Unpriced != recorded.Totals.Coverage.Possible {
		t.Fatalf("usage report differs from recorded zero/unpriced usage: %+v", recorded)
	}
	invalid := read
	invalid.Until = read.From
	r.mustFail(delivery.UsageReport, invalid, "", protocol.ErrRangeInvalid)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-usage")
	r.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: installed.ID}, "uninstall-usage")
	r = reopenPluginRuntime(t, r, &cfg)
	retained := *r.must(delivery.UsageReport, read, "").(*protocol.UsageReport)
	if retained.ObservedAt.Before(recorded.ObservedAt) || retained.From == nil || !retained.From.Equal(*read.From) || !retained.Until.Equal(retained.ObservedAt) {
		t.Fatalf("invalid observation range after restart: %+v", retained)
	}
	retained.ObservedAt, retained.Until = recorded.ObservedAt, recorded.Until
	if !reflect.DeepEqual(retained, *recorded) {
		t.Fatalf("uninstall changed accounting: before=%+v after=%+v", recorded, retained)
	}
}

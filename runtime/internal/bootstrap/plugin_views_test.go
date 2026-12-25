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
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, &chat.ResponseMetadata{Model: "claude-test"})
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "trajectory"))
	if !slices.ContainsFunc(installed.Details.Components, func(c protocol.PluginClientComponent) bool {
		return c.ID == "rename-session" && c.Scope == extension.ComponentScopeSession && c.Placement == extension.ComponentPlacementSessionAction && c.Export == "RenameSession"
	}) {
		t.Fatal("trajectory has no session rename action")
	}
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Inspection", WorkspaceID: testWorkspaceID(t, r.api, cfg.defaultWorkspacePath)}}, fixtureCommandKey("session")).(*protocol.SessionInfo)

	started, events, err := r.api.startObserved(t.Context(), session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Record an observation."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "view source observations")
	read := protocol.ListTrajectoryRequest{SessionKey: session.Key()}
	page := r.must(delivery.TrajectoryList, read, "").(*protocol.Page[protocol.Trace])
	var models, runs, items int
	for _, entry := range page.Data {
		switch entry.Kind {
		case "run":
			runs++
		case "modelCall":
			models++
		case "item":
			items++
		}
	}
	if models == 0 || runs == 0 || items == 0 {
		t.Fatalf("trajectory fixture lacks provider facts: %+v", page.Data)
	}
	descendants := read
	descendants.RunID = started.RunID
	descendants.IncludeChildren = true
	descendants.Limit = new(1)
	options := protocol.CommandOptions{}
	childObserved := false
	for {
		result := r.Endpoint().Invoke(t.Context(), delivery.TrajectoryList, descendants, options)
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
		observed := result.Value.(*protocol.Page[protocol.Trace])
		if len(observed.Data) != 1 {
			t.Fatal("canonical trajectory did not preserve the requested page bound")
		}
		if entry := observed.Data[0]; entry.Kind == "run" && entry.RunID != started.RunID {
			childObserved = true
		}
		if observed.NextCursor == "" {
			break
		}
		if descendants.Cursor == "" {
			changedScope := descendants
			changedScope.IncludeChildren = false
			changedScope.Cursor = observed.NextCursor
			result := r.Endpoint().Invoke(t.Context(), delivery.TrajectoryList, changedScope, options)
			if !errors.Is(result.Failure, protocol.ErrCursorInvalid) {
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
	saved := r.must(delivery.SessionsUpdate, rename, fixtureCommandKey("rename")).(*protocol.Session)
	if saved.Title != *rename.Title || saved.Version == "" || saved.Version == current.Version {
		t.Fatalf("session edit: %+v", saved)
	}
	r.mustFail(delivery.SessionsUpdate, rename, fixtureCommandKey("conflict"), protocol.ErrVersionConflict)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
	r = reopenPluginRuntime(t, r, &cfg)
	if replay := r.must(delivery.SessionsUpdate, rename, fixtureCommandKey("rename")); !reflect.DeepEqual(replay, saved) || !reflect.DeepEqual(r.must(delivery.SessionsGet, get, "").(*protocol.SessionInfo).Session, *saved) {
		t.Fatal("withdrawal and restart changed the edit or its receipt")
	}
	if got := r.must(delivery.TrajectoryList, read, "").(*protocol.Page[protocol.Trace]); !reflect.DeepEqual(got, page) {
		t.Fatal("disabling a rendering component changed retained trajectory evidence")
	}
}

func TestUsageComponentUsesCanonicalSummaryAndUninstallPreservesUsage(t *testing.T) {
	cfg := testRuntimeConfig(t)
	model := delegateRestartModel{chat.ModelFunc(func(context.Context, *chat.Request) (*chat.Response, error) {
		message := chat.NewAssistantMessage(chat.NewTextPart("Recorded zero usage"))
		return chat.NewResponse(&message, chat.FinishReasonStop, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{}})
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
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Reported zero"}}, fixtureCommandKey("usage-session")).(*protocol.SessionInfo)
	r.runText(session.ID, "Record zero usage.", fixtureCommandKey("zero"))
	read.From = new(time.Now().UTC().AddDate(0, 0, -7))
	recorded := r.must(delivery.UsageReport, read, "").(*protocol.UsageReport)
	if recorded.Runs != 1 || recorded.Sessions != 1 || recorded.Totals.Tokens == nil || recorded.Totals.Tokens.Input != "0" || recorded.Totals.Priced != 0 || recorded.Totals.Cost != nil {
		t.Fatalf("usage report differs from recorded zero/unpriced usage: %+v", recorded)
	}
	invalid := read
	invalid.Until = read.From
	r.mustFail(delivery.UsageReport, invalid, "", protocol.ErrRangeInvalid)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable-usage"))
	r.must(delivery.PluginsUninstall, r.retiredInstallation(installed.ID), fixtureCommandKey("uninstall-usage"))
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

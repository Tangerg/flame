package bootstrap

import (
	"context"
	"encoding/base64"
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
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framehost "github.com/Tangerg/frame/sdk/go/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestTrajectoryComponentReadsInstalledBytesAndCanonicalHistory(t *testing.T) {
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
	source := filepath.Join(firstPartyPackages, "trajectory")
	installed := r.installAndInspect(source, "install")
	index := slices.IndexFunc(installed.Selected.Components, func(component protocol.PluginClientComponent) bool {
		return component.ID == "trajectory"
	})
	if index < 0 || len(installed.Selected.Diagnostics) != 0 {
		t.Fatalf("first-party admission: %+v", installed.Selected)
	}
	component := installed.Selected.Components[index]
	if component.Scope != "session" || component.Placement != extension.ComponentPlacementWorkspaceView || component.Export != "Trajectory" {
		t.Fatalf("trajectory component: %+v", component)
	}
	request := protocol.ReadPluginResourceRequest{PluginReleaseRef: protocol.PluginReleaseRef{InstallationID: installed.ID, Digest: installed.Selected.Digest}, ComponentID: component.ID, Path: component.Entry}
	checkFailure := func(method delivery.Name, input any, want error) {
		t.Helper()
		result := r.Endpoint().Invoke(t.Context(), method, input, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
		if !errors.Is(result.Failure, want) {
			t.Fatalf("%s: %v, want %v", method, result.Failure, want)
		}
	}
	checkFailure(delivery.PluginsReadResource, request, protocol.ErrPluginDisabled)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable")
	resource := r.must(delivery.PluginsReadResource, request, "").(*protocol.PluginResource)
	authored, err := os.ReadFile(filepath.Join(source, request.Path))
	if err != nil {
		t.Fatal(err)
	}
	body, err := base64.StdEncoding.DecodeString(resource.Body)
	if err != nil || !reflect.DeepEqual(body, authored) {
		t.Fatal("resource did not come from the exact admitted package")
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
	checkFailure(delivery.SessionsTrajectory, descendants, protocol.ErrCapabilityNotNeg)
	options := protocol.CallMetadata{RequestMeta: meta}
	invoke := func(method delivery.Name, input any) *protocol.Page[protocol.TrajectoryEntry] {
		t.Helper()
		result := r.Endpoint().Invoke(t.Context(), method, input, options)
		if result.Failure != nil {
			t.Fatalf("%s: %v", method, result.Failure)
		}
		return result.Value.(*protocol.Page[protocol.TrajectoryEntry])
	}
	childObserved := false
	for {
		observed := invoke(delivery.SessionsTrajectory, descendants)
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
	missing := request
	missing.ComponentID = "missing"
	checkFailure(delivery.PluginsReadResource, missing, protocol.ErrPluginNotFound)
	stale := request
	stale.Digest = "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	checkFailure(delivery.PluginsReadResource, stale, protocol.ErrPluginStale)
	r = reopenPluginRuntime(t, r, &cfg)
	if got := r.must(delivery.PluginsReadResource, request, "").(*protocol.PluginResource); *got != *resource {
		t.Fatal("restart reinterpreted the admitted component bytes")
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable")
	checkFailure(delivery.PluginsReadResource, request, protocol.ErrPluginDisabled)
	if got := r.must(delivery.SessionsTrajectory, read, "").(*protocol.Page[protocol.TrajectoryEntry]); !reflect.DeepEqual(got, page) {
		t.Fatal("disabling a rendering component changed retained trajectory evidence")
	}
}

func TestMemoryComponentUsesInstalledPublicOperationsAndPreservesPrivateFacts(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	source := filepath.Join(firstPartyPackages, "memory")
	installed := r.installAndInspect(source, "install-memory")
	if len(installed.Selected.Diagnostics) != 0 || len(installed.Selected.Components) != 1 || installed.Selected.Components[0].Scope != "client" {
		t.Fatalf("memory admission: %+v", installed.Selected)
	}
	resourceRequest := protocol.ReadPluginResourceRequest{PluginReleaseRef: protocol.PluginReleaseRef{InstallationID: installed.ID, Digest: installed.Selected.Digest}, ComponentID: "memory", Path: installed.Selected.Components[0].Entry}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-memory")
	r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{Role: "memory", InstallationID: installed.ID, Contribution: "memory-provider"}, "select-memory")
	resource := r.must(delivery.PluginsReadResource, resourceRequest, "").(*protocol.PluginResource)
	authored, err := os.ReadFile(filepath.Join(source, resourceRequest.Path))
	body, decodeErr := base64.StdEncoding.DecodeString(resource.Body)
	if err != nil || decodeErr != nil || !reflect.DeepEqual(body, authored) {
		t.Fatalf("memory resource differs from admitted bytes: %v", err)
	}
	r.poMCPTools(&protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "memory"}, memoryToolsReady)
	for index, content := range []string{"first fact", "second fact"} {
		key := fmt.Sprintf("add-fact-%d", index+1)
		r.must(delivery.PluginsCall, memoryAddRequest(r, memorycontract.AddInput{Scope: memorycontract.AddInputScopeUser, Content: content}), key)
	}
	contracts, err := plugincontract.ParseCapability([]byte(memorycontract.CapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	query := memorycontract.ListInput{Scope: memorycontract.ListInputScopeUser, Limit: generatedNumber(t, "1")}
	for {
		input, err := framevalue.EncodeJSON(memorycontract.ListInput{Scope: memorycontract.ListInputScopeUser, Cursor: query.Cursor, Limit: query.Limit})
		if err != nil {
			t.Fatal(err)
		}
		request := protocol.CallPluginRequest{
			Route: protocol.PluginCallRoute{
				InstallationID: installed.ID,
				Digest:         installed.Selected.Digest,
				Contribution:   "memory-provider",
				Contract:       string(contracts.Identity().Bytes()),
				Method:         memorycontract.ListV3Method,
				Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
			},
			Input: string(input.Bytes()),
		}
		result := r.must(delivery.PluginsCall, request, "").(*protocol.CallPluginResponse)
		if result.Failure != nil {
			t.Fatalf("installed list refusal: %+v", result.Failure)
		}
		var page memorycontract.Page
		if err := json.Unmarshal([]byte(result.Output), &page); err != nil {
			t.Fatal(err)
		}
		canonical := readMemoryPage(r, query)
		if len(page.Rows) != 1 || len(canonical.Data) != 1 || page.Rows[0].Id != canonical.Data[0].Id || page.Rows[0].Content != canonical.Data[0].Content || page.NextCursor != canonical.NextCursor {
			t.Fatal("installed Memory operation differs from the private owner's canonical projection")
		}
		if page.NextCursor == "" {
			break
		}
		query.Cursor = page.NextCursor
	}
	r.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: installed.ID}, "uninstall-memory")
	result := memoryQueryResult(r, memorycontract.ListInput{Scope: memorycontract.ListInputScopeUser})
	if !errors.Is(result.Failure, protocol.ErrPluginUnavailable) {
		t.Fatalf("uninstalled Memory owner=%v", result.Failure)
	}
	retained := filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "memory.db")
	if _, err := os.Stat(retained); err != nil {
		t.Fatalf("uninstall discarded backend data: %v", err)
	}
}

func TestScheduleComponentUsesOwnBackendAndWithdrawalPreservesPrivateData(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	source := filepath.Join(firstPartyPackages, "schedules")
	installed := r.installAndInspect(source, "install-schedules")
	components := installed.Selected.Components
	global := slices.IndexFunc(components, func(value protocol.PluginClientComponent) bool {
		return value.ID == "schedules"
	})
	project := slices.IndexFunc(components, func(value protocol.PluginClientComponent) bool {
		return value.ID == "project-schedules"
	})
	if len(installed.Selected.Diagnostics) != 0 || len(components) != 2 ||
		global < 0 || project < 0 || components[global].Contribution != "schedules-provider" ||
		components[project].Placement != "projectView" ||
		components[project].Contribution != components[global].Contribution {
		t.Fatalf("schedule admission: %+v", installed.Selected)
	}
	component := components[global]
	resource := protocol.ReadPluginResourceRequest{PluginReleaseRef: protocol.PluginReleaseRef{InstallationID: installed.ID, Digest: installed.Selected.Digest}, ComponentID: component.ID, Path: component.Entry}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-schedules")
	r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{Role: "schedules", InstallationID: installed.ID, Contribution: "schedules-provider"}, "select-schedules")
	projection := r.must(delivery.PluginsReadResource, resource, "").(*protocol.PluginResource)
	body, err := base64.StdEncoding.DecodeString(projection.Body)
	authored, readErr := os.ReadFile(filepath.Join(source, component.Entry))
	if err != nil || readErr != nil || string(body) != string(authored) {
		t.Fatalf("schedule component bytes: %v, %v", err, readErr)
	}
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "schedules"}
	r.poMCPTools(&server, scheduleToolsReady)
	for index, cron := range []string{"0 * * * *", "0 9 * * *"} {
		readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesDraft{Enabled: true, Title: "Inspect", Instructions: "Inspect current work", Cron: cron, TimeZone: "UTC"}), fmt.Sprintf("create-%d", index))
	}
	contracts, err := plugincontract.ParseCapability([]byte(testsupport.SchedulesCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	query := protocol.PageQuery{Limit: new(1)}
	seen := map[string]bool{}
	for {
		input, err := json.Marshal(testsupport.SchedulesListInput{Cursor: query.Cursor, Limit: schedulePageLimit(t, query.Limit)})
		if err != nil {
			t.Fatal(err)
		}
		installedReply := r.must(delivery.PluginsCall, protocol.CallPluginRequest{
			Route: protocol.PluginCallRoute{
				InstallationID: installed.ID,
				Digest:         installed.Selected.Digest,
				Contribution:   "schedules-provider",
				Contract:       string(contracts.Identity().Bytes()),
				Method:         testsupport.SchedulesListV2Method,
				Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
			},
			Input: string(input),
		}, "").(*protocol.CallPluginResponse)
		var page testsupport.SchedulesPage
		if err := json.Unmarshal([]byte(installedReply.Output), &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Rows) != 1 || page.Rows[0].Title != "Inspect" || page.Rows[0].Instructions != "Inspect current work" || generatedInteger(t, page.Rows[0].Revision) != 1 {
			t.Fatal("installed schedule query lost accepted owner data")
		}
		if seen[page.Rows[0].Id] {
			t.Fatal("installed schedule page repeated an ID")
		}
		seen[page.Rows[0].Id] = true
		if page.NextCursor == "" {
			break
		}
		query.Cursor = page.NextCursor
	}
	if len(seen) != 2 {
		t.Fatalf("installed schedule traversal omitted accepted rows: %v", seen)
	}

	r = reopenPluginRuntime(t, r, &cfg)
	restarted := r.must(delivery.PluginsList, struct{}{}, "").(*protocol.List[protocol.PluginInstallation])
	if !reflect.DeepEqual(restarted.Data[0].Selected.Components, installed.Selected.Components) {
		t.Fatal("restart changed admitted components")
	}
	r.poMCPTools(&server, scheduleToolsReady)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-schedules")
	refused := r.Endpoint().Invoke(t.Context(), delivery.PluginsReadResource, resource, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if !errors.Is(refused.Failure, protocol.ErrPluginDisabled) {
		t.Fatalf("disabled schedule page: %v", refused.Failure)
	}
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	if err := r.framework.WaitRetired(ctx, framehost.InstallationID(installed.ID)); err != nil {
		t.Fatalf("retire disabled schedule backend before uninstall: %v", err)
	}
	r.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: installed.ID}, "uninstall-schedules")
	result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: installed.ID,
			Digest:         installed.Selected.Digest,
			Contribution:   "schedules-provider",
			Contract:       string(contracts.Identity().Bytes()),
			Method:         testsupport.SchedulesListV2Method,
			Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
		},
		Input: `{"cursor":""}`,
	}, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if !errors.Is(result.Failure, protocol.ErrPluginNotFound) {
		t.Fatalf("uninstalled Schedule owner=%v", result.Failure)
	}
	retained := filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "schedules.db")
	if _, err := os.Stat(retained); err != nil {
		t.Fatalf("uninstall discarded backend data: %v", err)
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
	source, err := filepath.Abs(filepath.Join(firstPartyPackages, "usage"))
	if err != nil {
		t.Fatal(err)
	}
	installed := r.installAndInspect(source, "install-usage")
	if len(installed.Selected.Diagnostics) != 0 || len(installed.Selected.Components) != 1 {
		t.Fatalf("usage admission: %+v", installed.Selected)
	}
	release := protocol.PluginReleaseRef{InstallationID: installed.ID, Digest: installed.Selected.Digest}
	component := installed.Selected.Components[0]
	resourceRequest := protocol.ReadPluginResourceRequest{PluginReleaseRef: release, ComponentID: component.ID, Path: component.Entry}
	read := protocol.UsageSummaryRequest{}
	refused := func(input any, method delivery.Name, want error) {
		t.Helper()
		result := r.Endpoint().Invoke(t.Context(), method, input, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
		if !errors.Is(result.Failure, want) {
			t.Fatalf("%s: %v, want %v", method, result.Failure, want)
		}
	}
	refused(resourceRequest, delivery.PluginsReadResource, protocol.ErrPluginDisabled)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-usage")
	resource := r.must(delivery.PluginsReadResource, resourceRequest, "").(*protocol.PluginResource)
	body, err := base64.StdEncoding.DecodeString(resource.Body)
	if err != nil {
		t.Fatal(err)
	}
	authored, err := os.ReadFile(filepath.Join(source, component.Entry))
	if err != nil || string(body) != string(authored) {
		t.Fatalf("usage resource differs from admitted bytes: %v", err)
	}
	if empty := r.must(delivery.UsageSummary, read, "").(*protocol.UsageSummary); empty.Runs != 0 {
		t.Fatalf("empty usage invented runs: %+v", empty)
	}
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Reported zero"}, "usage-session").(*protocol.Session)
	_, events, err := r.api.StartRun(t.Context(), protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Record zero usage."}}})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "usage source record")
	var recorded *protocol.UsageSummary
	for _, days := range []*int{nil, new(7), new(30)} {
		read.SinceDays = days
		recorded = r.must(delivery.UsageSummary, read, "").(*protocol.UsageSummary)
		if recorded.Runs != 1 || recorded.Sessions != 1 || recorded.Total.InputTokens != 0 || recorded.Total.CostUSD != nil {
			t.Fatalf("usage report differs from recorded zero/unpriced usage: %+v", recorded)
		}
	}
	invalid := read
	invalid.SinceDays = new(0)
	refused(invalid, delivery.UsageSummary, protocol.ErrInvalidParams)
	assertRetainedReport := func(phase string, actual *protocol.UsageSummary) {
		t.Helper()
		if actual.ObservedAt.Before(recorded.ObservedAt) || actual.Since == nil || !actual.Since.Equal(actual.ObservedAt.AddDate(0, 0, -*read.SinceDays)) {
			t.Fatalf("%s returned an invalid observation range: %+v", phase, actual)
		}
		retained := *actual
		retained.ObservedAt, retained.Since = recorded.ObservedAt, recorded.Since
		if !reflect.DeepEqual(retained, *recorded) {
			t.Fatalf("%s changed accounting records: before=%+v after=%+v", phase, recorded, actual)
		}
	}
	r = reopenPluginRuntime(t, r, &cfg)
	assertRetainedReport("restart", r.must(delivery.UsageSummary, read, "").(*protocol.UsageSummary))
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-usage")
	refused(resourceRequest, delivery.PluginsReadResource, protocol.ErrPluginDisabled)
	r.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: installed.ID}, "uninstall-usage")
	assertRetainedReport("uninstall", r.must(delivery.UsageSummary, read, "").(*protocol.UsageSummary))
}

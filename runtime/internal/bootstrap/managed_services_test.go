package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
)

func openScheduleTool(t *testing.T, call chat.ToolCall) (*poMCPRuntime, *installedFixture) {
	t.Helper()
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = scriptedProviders{model: chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("Schedule"), nil
		}
		return nextScriptedCall(request, "Done.", call)
	})}
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	r.awaitTool(installed.ID, call.Name)
	return r, installed
}

func TestScheduleModelToolCommitsToBackendAndInvalidatesHumanReads(t *testing.T) {
	folder := t.TempDir()
	args := generatedJSON(t, map[string]any{
		"title": "model-owned schedule", "instructions": "inspect progress", "cron": "0 0 1 1 *",
		"locator": protocol.Locator{Kind: protocol.LocatorHostPath, Path: folder},
	})
	r, installed := openScheduleTool(t, chat.ToolCall{ID: "create", Name: "schedules_create", Arguments: args.String()})
	waitForChange := watchPluginData(r, installed.source("schedules-provider"))
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Schedule from model"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	r.runText(session.ID, "Create a recurring progress inspection.", fixtureCommandKey("schedule-tool-start"))
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || page.Rows[0].Title != "model-owned schedule" {
		t.Fatalf("model Tool did not reach the human fact owner: %+v", page.Rows)
	}
	if id := page.Rows[0].WorkspaceId; id == nil || *id != testWorkspaceID(t, r.api, folder) {
		t.Fatalf("model Tool selected the wrong workspace: %+v", page.Rows[0])
	}
	waitForChange()
}

func TestListingSchedulesLeavesHumanReadersCurrent(t *testing.T) {
	const name = "schedules_list"
	r, installed := openScheduleTool(t, chat.ToolCall{ID: "list", Name: name, Arguments: "{}"})
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, fixtureCommandKey("schedule query")).(*protocol.SessionInfo)
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	_, events, err := r.api.subscribe[*protocol.CatalogStart, protocol.CatalogEvent](ctx, "runtime.watch", protocol.WatchRuntimeRequest{
		Topics: []protocol.Topic{{Name: protocol.TopicContribution, Source: new(installed.source("schedules-provider"))}, {Name: protocol.TopicSessions}},
	})
	if err != nil {
		t.Fatal(err)
	}
	view := awaitBoundary(t, r.startText(session.ID, "List my schedules.", fixtureCommandKey("list schedules")), "the schedule query")
	if !slices.ContainsFunc(view.Items.Data, func(item protocol.Item) bool {
		return item.Body.Tool != nil && item.Body.Tool.Name == name && item.State == protocol.ItemSettled
	}) {
		t.Fatal("the model did not receive the list of schedules")
	}

	// The next commit marks the end of the query's events on this stream.
	next := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, fixtureCommandKey("after the query")).(*protocol.SessionInfo)
	for event, err := range events {
		if err != nil {
			t.Fatal(err)
		}
		if event.Affects(protocol.TopicContribution) {
			t.Fatal("listing schedules told human readers their schedules had changed")
		}
		if event.SessionID() == next.ID {
			return
		}
	}
	t.Fatal("the session following the query was not announced")
}

func TestMemoryKeepsItsPrivateFactsWhileDisabledAndAfterRemoval(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	r.awaitTool(installed.ID, "memory_search")
	add := func(content string) protocol.CallPluginRequest {
		return memoryAddRequest(r, installed.ID, testsupport.MemoryAddV3Input{Scope: testsupport.MemoryAddV3InputScopeUser, Content: content})
	}
	fact := mustMemoryAdd(r, add("owned fact"), fixtureCommandKey("fact"))
	reused := r.invoke(delivery.PluginsCall, add("different fact"), fixtureCommandKey("fact"))
	if !errors.Is(reused.Failure, protocol.ErrKeyConflict) {
		t.Fatalf("private command identity conflict=%v", reused.Failure)
	}
	query := testsupport.MemoryListV3Input{Scope: testsupport.MemoryListV3InputScopeUser}
	list := memoryRequest(r, installed.ID, testsupport.MemoryListV3Method, query)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
	if result := r.invoke(delivery.PluginsCall, list, ""); !errors.Is(result.Failure, protocol.ErrPluginUnavailable) {
		t.Fatalf("query against disabled owner: %v", result.Failure)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("reenable"))
	r.awaitTool(installed.ID, "memory_search")
	other := mustMemoryAdd(r, add("second fact"), fixtureCommandKey("other"))
	query.Limit = generatedNumber(t, "1")
	page := readMemoryPage(r, installed.ID, query)
	if len(page.Rows) != 1 || page.NextCursor == "" {
		t.Fatalf("first page = %+v, want one fact and a continuation", page)
	}
	query.Cursor = page.NextCursor
	last := readMemoryPage(r, installed.ID, query)
	if len(last.Rows) != 1 || last.NextCursor != "" {
		t.Fatalf("unexpected last page of facts: %+v", last)
	}
	got := []framevalue.JSON{generatedJSON(t, page.Rows[0]), generatedJSON(t, last.Rows[0])}
	if !slices.Contains(got, generatedJSON(t, fact)) || !slices.Contains(got, generatedJSON(t, other)) {
		t.Fatalf("paged facts differ from original receipts: %v", got)
	}
	requirePrivateDataAfterUninstall(r, cfg, list, "memory.db")
}

func requirePrivateDataAfterUninstall(r *poMCPRuntime, cfg assemblyConfig, list protocol.CallPluginRequest, database string) {
	t := r.t
	t.Helper()
	id := list.Source.InstallationID
	r.must(delivery.PluginsSetEnablement, r.enablement(id, false), fixtureCommandKey("withdraw-owner"))
	r.must(delivery.PluginsUninstall, r.retiredInstallation(id), fixtureCommandKey("uninstall-owner"))
	if result := r.invoke(delivery.PluginsCall, list, ""); !errors.Is(result.Failure, protocol.ErrSourceChanged) {
		t.Fatalf("query against uninstalled owner: %v", result.Failure)
	}
	r.close()
	path := filepath.Join(cfg.stores.DataDirectory, "plugins", "data", id, database)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("uninstall discarded private data: %v", err)
	}
	// A normal shutdown leaves the last writes in the retained database.
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(path + suffix); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %s%s to be gone after shutdown, stat returned %v", database, suffix, err)
		}
	}
}

func TestScheduleManualCommandReplaysAcceptedRunAcrossDisableAndRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	r.awaitTool(installed.ID, "schedules_list")
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured title", Instructions: "captured instructions", Cron: "0 * * * *", TimeZone: "UTC", Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "hostPath", Path: &cfg.defaultWorkspacePath}}), fixtureCommandKey("create"))
	request := scheduleRunRequest(r, saved.Id)
	accepted := readScheduleRun(r, request, fixtureCommandKey("manual"))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable-schedules"))
	waitForProtocolRunTerminal(t, t.Context(), r.api, accepted.RunId)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("reenable-schedules"))
	r.awaitTool(installed.ID, "schedules_list")
	replay := readScheduleRun(r, request, fixtureCommandKey("manual"))
	if *replay != *accepted {
		t.Fatal("manual replay opened another Run")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	r.awaitTool(installed.ID, "schedules_list")
	replay = readScheduleRun(r, request, fixtureCommandKey("manual"))
	if *replay != *accepted {
		t.Fatal("restart reopened an accepted Run")
	}
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || page.Rows[0].Revision != saved.Revision || page.Rows[0].Title != saved.Title || page.Rows[0].Instructions != saved.Instructions {
		t.Fatalf("running a schedule changed its definition: %+v", page.Rows)
	}
	if latest := page.Rows[0].LatestRun; latest == nil || latest.RunId != accepted.RunId || latest.SessionId != accepted.SessionId {
		t.Fatalf("the schedule names another latest Run: %+v", latest)
	}
	list := r.selectedRequest("schedules", testsupport.SchedulesListV2Method, testsupport.SchedulesListV2Input{})
	requirePrivateDataAfterUninstall(r, cfg, list, "schedules.db")
}

func watchPluginData(r *poMCPRuntime, source protocol.Source) func() {
	t := r.t
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	t.Cleanup(cancel)
	subscription := r.Endpoint().Invoke(ctx, delivery.RuntimeWatch, protocol.WatchRuntimeRequest{
		Topics: []protocol.Topic{{Name: protocol.TopicContribution, Source: &source}},
	}, protocol.CommandOptions{})
	if subscription.Failure != nil {
		t.Fatal(subscription.Failure)
	}
	return func() {
		t.Helper()
		defer cancel()
		for event, err := range subscription.Events {
			if err != nil {
				t.Fatal(err)
			}
			if event.(protocol.CatalogEvent).Affects(protocol.TopicContribution) {
				return
			}
		}
		t.Fatalf("plugin subscription ended before invalidation: %v", ctx.Err())
	}
}

func TestScheduleLostCreateReplyReplaysAfterRevocationAndRestart(t *testing.T) {
	source, evidence := probeFirstParty(t, "schedules", messageFault{method: testsupport.SchedulesCreateV2Method, mode: "response"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	r.awaitTool(installed.ID, "schedules_list")
	waitForChange := watchPluginData(r, installed.source("schedules-provider"))
	request := scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured schedule", Instructions: "inspect captured work", Cron: "0 0 1 1 *", TimeZone: "UTC", Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "hostPath", Path: &cfg.defaultWorkspacePath}})
	committed := readScheduleCreate(r, request, fixtureCommandKey("lost-create"))
	waitForChange()
	if withheld := withheldResult[testsupport.SchedulesCreateV2Output](t, evidence); withheld.Id != committed.Id {
		t.Fatalf("the lost reply was replaced: %+v, want %+v", committed, withheld)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("reenable"))
	r.awaitTool(installed.ID, "schedules_list")
	replay := readScheduleCreate(r, request, fixtureCommandKey("lost-create"))
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || generatedJSON(t, page.Rows[0]) != generatedJSON(t, replay) || replay.Id != committed.Id {
		t.Fatalf("lost create repeated mutation: %+v", page.Rows)
	}
}

func readScheduleRunWithLostReply(r *poMCPRuntime, request protocol.CallPluginRequest, evidence string) testsupport.SchedulesRunNowV2Output {
	t := r.t
	t.Helper()
	accepted := *readScheduleRun(r, request, fixtureCommandKey("lost-manual"))
	if withheld := withheldResult[testsupport.SchedulesRunNowV2Output](t, evidence); withheld != accepted {
		t.Fatalf("the lost reply was replaced: %+v, want %+v", accepted, withheld)
	}
	run := r.must(delivery.RunsGet, getRunRequest(t, r.api, accepted.RunId), "").(*protocol.RunDetail).Run
	if run.SessionID != accepted.SessionId {
		t.Fatalf("the reply did not identify the admitted Run: %+v", run)
	}
	return accepted
}

func TestScheduleRunNowReplyLossRetainsAcceptanceAfterRestartAndSessionDeletion(t *testing.T) {
	source, evidence := probeFirstParty(t, "schedules", messageFault{method: testsupport.SchedulesRunNowV2Method, mode: "response"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	r.awaitTool(installed.ID, "schedules_list")
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured title", Instructions: "captured instructions", Cron: "0 0 1 1 *", TimeZone: "UTC", Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "hostPath", Path: &cfg.defaultWorkspacePath}}), fixtureCommandKey("create"))
	request := scheduleRunRequest(r, saved.Id)
	accepted := readScheduleRunWithLostReply(r, request, evidence)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
	waitForProtocolRunTerminal(t, t.Context(), r.api, accepted.RunId)
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.SessionsDelete, deletionRequest(t, r.api, accepted.SessionId), fixtureCommandKey("delete-accepted"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("reenable"))
	r.awaitTool(installed.ID, "schedules_list")
	for range 2 {
		replay := readScheduleRun(r, request, fixtureCommandKey("lost-manual"))
		if *replay != accepted {
			t.Fatalf("manual replay changed acceptance: %+v", replay)
		}
	}
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || page.Rows[0].Revision != saved.Revision {
		t.Fatalf("manual replay advanced definition: %+v", page.Rows)
	}
	sessions := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.SessionCard])
	if len(sessions.Data) != 0 {
		t.Fatal("retired acceptance recreated its Session")
	}
}

func TestScheduleLostRunNowReplyRetainsCapturedWorkOnStartup(t *testing.T) {
	source, evidence := probeFirstParty(t, "schedules", messageFault{method: testsupport.SchedulesRunNowV2Method, mode: "response"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	r.awaitTool(installed.ID, "schedules_list")
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured title", Instructions: "captured instructions", Cron: "0 0 1 1 *", TimeZone: "UTC", Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "hostPath", Path: &cfg.defaultWorkspacePath}}), fixtureCommandKey("create"))
	request := scheduleRunRequest(r, saved.Id)
	accepted := readScheduleRunWithLostReply(r, request, evidence)
	r.restartBackend(installed.ID)
	r.awaitTool(installed.ID, "schedules_list")
	title, instructions := "edited title", "edited instructions"
	r.must(delivery.PluginsCall, scheduleUpdateRequest(r, testsupport.SchedulesUpdateV2Input{Id: saved.Id, ExpectedRevision: saved.Revision, Title: &title, Instructions: &instructions}), fixtureCommandKey("edit-after-capture"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.awaitTool(installed.ID, "schedules_list")
	run := r.must(delivery.RunsGet, getRunRequest(t, r.api, accepted.RunId), "").(*protocol.RunDetail).Run
	if run.SessionID != accepted.SessionId {
		t.Fatalf("startup changed the accepted Run's Session: %+v", run)
	}
	session := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: accepted.SessionId}, "").(*protocol.SessionInfo)
	if session.Title != saved.Title {
		t.Fatalf("startup rewrote captured execution: %+v", session)
	}
	items, err := r.api.query[*protocol.ItemPage](t.Context(), "items.list", protocol.ListItemsRequest{SessionKey: session.Key(), RunID: accepted.RunId, Order: protocol.ItemOrderAsc})
	if err != nil {
		t.Fatal(err)
	}
	capturedInput := false
	for _, item := range items.Data {
		if item.Kind != protocol.ItemUser {
			continue
		}
		if len(item.Body.Blocks) != 1 || item.Body.Blocks[0].Text != saved.Instructions {
			t.Fatalf("startup replaced captured instructions: %+v", item.Body.Blocks)
		}
		capturedInput = true
	}
	if !capturedInput {
		t.Fatal("startup opening omitted captured instructions")
	}
	replay := readScheduleRun(r, request, fixtureCommandKey("lost-manual"))
	if *replay != accepted {
		t.Fatalf("startup recovery repeated admission: %+v", replay)
	}
	sessions := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.SessionCard])
	if len(sessions.Data) != 1 {
		t.Fatalf("startup recovery created extra Sessions: %+v", sessions.Data)
	}
}

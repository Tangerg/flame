package bootstrap

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestScheduleModelToolCommitsToBackendAndInvalidatesHumanReads(t *testing.T) {
	const name = "schedules_create"
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("schedule"), nil
		}
		for _, message := range request.Messages {
			for _, part := range message.Parts {
				if part.ToolResult != nil && part.ToolResult.Name == name {
					return completedTextResponse("scheduled"), nil
				}
			}
		}
		call := loadToolsCall("discover", name)
		for _, definition := range request.Tools {
			if definition.Name == name {
				call = chat.ToolCall{ID: "create", Name: name, Arguments: `{"title":"model-owned schedule","instructions":"inspect progress","cron":"0 0 1 1 *"}`}
			}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	cfg.approvalMode = approval.ModeYolo
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	server := new(installedServerKey(installed.ID, "schedules"))
	r.poMCPTools(server, scheduleToolsReady)
	waitForChange := watchPluginData(r, installed.source("schedules-provider"))
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Schedule from model"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	r.runText(session.ID, "Create a recurring progress inspection.", fixtureCommandKey("schedule-tool-start"))
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || page.Rows[0].Title != "model-owned schedule" {
		t.Fatalf("model Tool did not reach the human fact owner: %+v", page.Rows)
	}
	waitForChange()
}

func TestMemoryServiceHasOneSelectedOwnerAndReenableRetainsItsPrivateFacts(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	source := filepath.Join(firstPartyPackages, "memory")
	first := poMCPActivate(r, source)
	server := func(id string) *string {
		return new(installedServerKey(id, "memory"))
	}
	r.poMCPTools(server(first.ID), memoryToolsReady)
	invalid := r.selectedRequest("memory", memorycontract.MaintainV2Method, memorycontract.MaintainV2Input{
		Compacted: true, SessionId: "unparsed session", Project: cfg.defaultWorkspacePath,
		Conversation: &memorycontract.Conversation{MessageCount: generatedNumber(t, "4"), Transcript: "captured conversation"},
	})
	requireReplayablePluginRefusal(t, r, invalid, pluginsdk.InvalidInputCode)
	fact := mustMemoryAdd(r, memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "owned fact"}), fixtureCommandKey("fact"))
	second := r.installAndInspect(source, fixtureCommandKey("second-install"))

	enabled := r.invoke(delivery.PluginsSetEnablement, r.enablement(second.ID, true), fixtureCommandKey("second-enable"))
	if enabled.Failure != nil || !enabled.Value.(*protocol.PluginInstallation).Enabled {
		t.Fatalf("second candidate was not enabled: %v", enabled.Failure)
	}
	choice := r.role("memory")
	if choice.Resolved == nil || choice.Resolved.InstallationID != first.ID {
		t.Fatalf("enabling another candidate changed the owner: %+v", choice)
	}
	reused := r.invoke(delivery.PluginsCall, memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "different fact"}), fixtureCommandKey("fact"))
	if !errors.Is(reused.Failure, protocol.ErrKeyConflict) {
		t.Fatalf("private command identity conflict=%v", reused.Failure)
	}
	query := memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser}
	list := r.selectedRequest("memory", memorycontract.ListV3Method, query)
	r.must(delivery.PluginsSetEnablement, r.enablement(first.ID, false), fixtureCommandKey("disable"))
	if result := r.invoke(delivery.PluginsCall, list, ""); !errors.Is(result.Failure, protocol.ErrPluginUnavailable) {
		t.Fatalf("query against disabled owner: %v", result.Failure)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(first.ID, true), fixtureCommandKey("reenable"))
	r.poMCPTools(server(first.ID), memoryToolsReady)
	other := mustMemoryAdd(r, memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "second fact"}), fixtureCommandKey("other"))
	query.Limit = generatedNumber(t, "1")
	page := readMemoryPage(r, query)
	if len(page.Rows) != 1 || page.NextCursor == "" {
		t.Fatalf("expected another page of facts: %+v", page)
	}
	query.Cursor = page.NextCursor
	last := readMemoryPage(r, query)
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
	if _, err := os.Stat(filepath.Join(cfg.stores.DataDirectory, "plugins", "data", id, database)); err != nil {
		t.Fatalf("uninstall discarded private data: %v", err)
	}
}

func TestScheduleManualCommandReplaysAcceptedRunAcrossDisableAndRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	server := new(installedServerKey(installed.ID, "schedules"))
	r.poMCPTools(server, scheduleToolsReady)
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured title", Instructions: "captured instructions", Cron: "0 * * * *", TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath}), fixtureCommandKey("create"))
	request := scheduleRunRequest(r, saved.Id)
	accepted := readScheduleRun(r, request, fixtureCommandKey("manual"))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable-schedules"))
	waitForProtocolRunTerminal(t, t.Context(), r.api, accepted.RunId)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("reenable-schedules"))
	r.poMCPTools(server, scheduleToolsReady)
	replay := readScheduleRun(r, request, fixtureCommandKey("manual"))
	if *replay != *accepted {
		t.Fatal("manual replay opened another Run")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server, scheduleToolsReady)
	replay = readScheduleRun(r, request, fixtureCommandKey("manual"))
	if *replay != *accepted {
		t.Fatal("restart reopened an accepted Run")
	}
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || generatedInteger(t, page.Rows[0].Revision) != generatedInteger(t, saved.Revision)+1 {
		t.Fatalf("acceptance replay advanced definition again=%+v", page.Rows)
	}
	if page.Rows[0].Title != saved.Title || page.Rows[0].Instructions != saved.Instructions {
		t.Fatalf("restart altered the schedule: %+v", page.Rows[0])
	}
	list := r.selectedRequest("schedules", testsupport.SchedulesListV2Method, testsupport.SchedulesListV2Input{})
	requirePrivateDataAfterUninstall(r, cfg, list, "schedules.db")
}

func TestMemoryCommittedReplyLossReplaysFromItsSingleOwner(t *testing.T) {
	source, evidence := probeFirstParty(t, "memory", messageFault{method: "flame.memory/add.v3", mode: "response"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	if len(installed.Details.Diagnostics) != 0 {
		t.Fatalf("response-loss fixture admission=%+v", installed.Details.Diagnostics)
	}
	server := installedServerKey(installed.ID, "memory")
	r.poMCPTools(&server, memoryToolsReady)
	waitForChange := watchPluginData(r, installed.source("memory-provider"))
	request := memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "committed before transport loss"})
	lost := r.invoke(delivery.PluginsCall, request, fixtureCommandKey("lost"))
	if lost.Failure == nil {
		t.Fatal("withheld reply appeared successful")
	}
	if _, err := os.Stat(evidence); err != nil {
		t.Fatalf("backend did not commit before response loss: %v", err)
	}
	waitForChange()
	installed = stageCommandReplacement(t, r, installed, source)
	assertUnresolvedInstallationIsHeld(t, r, installed, protocol.ErrEffectUnresolved)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable-memory"))
	r = reopenPluginRuntime(t, r, &cfg)
	assertUnresolvedInstallationIsHeld(t, r, installed, protocol.ErrEffectUnresolved)
	pending := r.invoke(delivery.PluginsCall, request, fixtureCommandKey("lost"))
	if !errors.Is(pending.Failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("disabled original command became a definite result: %v", pending.Failure)
	}
	for _, include := range []bool{false, true} {
		query := protocol.GetCommandRequest{Key: fixtureCommandKey("lost"), IncludeResult: &include}
		proof := r.must(delivery.CommandsGet, query, "").(*protocol.CommandLookup)
		if proof.Outcome != protocol.DecisionDone || proof.Receipt == nil || proof.Receipt.Source == nil || proof.Receipt.Source.Release != installed.Selected.Digest ||
			proof.Decision != nil || proof.Body == nil || (include && proof.Body.State != protocol.BodyRedacted) || (!include && proof.Body.State != protocol.BodyNotRequested) {
			t.Fatalf("withdrawn owner did not attest its decision without disclosure: %+v", proof)
		}
	}
	if r.installation(installed.ID).Enabled {
		t.Fatal("receipt verification reactivated the withdrawn server")
	}
	if call := r.invoke(delivery.PluginsCall, request, fixtureCommandKey("new-after-disable")); call.Failure == nil {
		t.Fatal("withdrawn installation acquired dispatch authority")
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("reenable-memory"))
	r.poMCPTools(&server, memoryToolsReady)
	replay := mustMemoryAdd(r, request, fixtureCommandKey("lost"))
	page := readMemoryPage(r, memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser})
	if len(page.Rows) != 1 || generatedJSON(t, page.Rows[0]) != generatedJSON(t, replay) {
		t.Fatalf("lost reply replay repeated the mutation=%+v", page.Rows)
	}
	r.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{
		ReleaseID: protocol.ReleaseID{InstallationID: installed.ID, Release: installed.Selected.Digest}, Version: r.installation(installed.ID).Version,
		Servers: map[string]bool{"memory": false},
	}, "configure-after-receipt")
}

func assertUnresolvedInstallationIsHeld(t *testing.T, r *poMCPRuntime, installed *installedFixture, removalError error) {
	t.Helper()
	if len(installed.Details.Servers) == 0 {
		t.Fatal("command fixture has no declared backend")
	}
	server := installed.Details.Servers[0].ID
	unchanged := protocol.ConfigurePluginRequest{Servers: map[string]bool{server: !slices.Contains(installed.DisabledServers, server)}, ReleaseID: protocol.ReleaseID{InstallationID: installed.ID, Release: installed.Selected.Digest}, Version: r.installation(installed.ID).Version}
	result := r.invoke(delivery.PluginsConfigure, unchanged, rand.Text())
	if result.Failure != nil {
		t.Fatalf("unchanged configuration replaced the retained binding: %v", result.Failure)
	}

	change := false
	if slices.Contains(installed.DisabledServers, server) {
		change = true
	}
	for _, action := range []struct {
		method delivery.Name
		input  any
		want   error
	}{
		{delivery.PluginsUninstall, r.uninstall(installed.ID), removalError},
		{delivery.PluginsConfigure, protocol.ConfigurePluginRequest{ReleaseID: protocol.ReleaseID{InstallationID: installed.ID, Release: installed.Selected.Digest}, Version: r.installation(installed.ID).Version, Servers: map[string]bool{server: change}}, protocol.ErrPluginInUse},
	} {
		result := r.invoke(action.method, action.input, rand.Text())
		if !errors.Is(result.Failure, action.want) {
			t.Fatalf("unresolved command did not pin its installation for %s: %v, want %v", action.method, result.Failure, action.want)
		}
	}
	if installed.Staged != nil {
		result := r.invoke(delivery.PluginsSelect, selectStaged(r.installation(installed.ID)), rand.Text())
		if !errors.Is(result.Failure, protocol.ErrReleaseUnavailable) {
			t.Fatalf("unresolved command did not pin its release: %v", result.Failure)
		}
	}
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
	server := new(installedServerKey(installed.ID, "schedules"))
	r.poMCPTools(server, scheduleToolsReady)
	waitForChange := watchPluginData(r, installed.source("schedules-provider"))
	request := scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured schedule", Instructions: "inspect captured work", Cron: "0 0 1 1 *", TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath})
	lost := r.invoke(delivery.PluginsCall, request, fixtureCommandKey("lost-create"))
	if lost.Failure == nil {
		t.Fatal("withheld create reply appeared successful")
	}
	waitForChange()
	committed := withheldResult[testsupport.SchedulesCreateV2Output](t, evidence)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("reenable"))
	r.poMCPTools(server, scheduleToolsReady)
	replay := readScheduleCreate(r, request, fixtureCommandKey("lost-create"))
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || generatedJSON(t, page.Rows[0]) != generatedJSON(t, replay) || replay.Id != committed.Id {
		t.Fatalf("lost create repeated mutation: %+v", page.Rows)
	}
}

func loseManualScheduleReply(r *poMCPRuntime, request protocol.CallPluginRequest, evidence string) testsupport.SchedulesRunNowV2Output {
	t := r.t
	t.Helper()
	if lost := r.invoke(delivery.PluginsCall, request, fixtureCommandKey("lost-manual")); lost.Failure == nil {
		t.Fatal("withheld manual reply appeared successful")
	}
	accepted := withheldResult[testsupport.SchedulesRunNowV2Output](t, evidence)
	run := r.must(delivery.RunsGet, getRunRequest(t, r.api, accepted.RunId), "").(*protocol.RunDetail).Run
	if run.SessionID != accepted.SessionId {
		t.Fatalf("the withheld reply did not identify the admitted Run: %+v", run)
	}
	return accepted
}

func TestScheduleRunNowReplyLossRetainsAcceptanceAfterRestartAndSessionDeletion(t *testing.T) {
	source, evidence := probeFirstParty(t, "schedules", messageFault{method: testsupport.SchedulesRunNowV2Method, mode: "response"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := new(installedServerKey(installed.ID, "schedules"))
	r.poMCPTools(server, scheduleToolsReady)
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured title", Instructions: "captured instructions", Cron: "0 0 1 1 *", TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath}), fixtureCommandKey("create"))
	request := scheduleRunRequest(r, saved.Id)
	accepted := loseManualScheduleReply(r, request, evidence)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
	waitForProtocolRunTerminal(t, t.Context(), r.api, accepted.RunId)
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.SessionsDelete, deletionRequest(t, r.api, accepted.SessionId), fixtureCommandKey("delete-accepted"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("reenable"))
	r.poMCPTools(server, scheduleToolsReady)
	for range 2 {
		replay := readScheduleRun(r, request, fixtureCommandKey("lost-manual"))
		if *replay != accepted {
			t.Fatalf("manual replay changed acceptance: %+v", replay)
		}
	}
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || generatedInteger(t, page.Rows[0].Revision) != generatedInteger(t, saved.Revision)+1 {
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
	server := installedServerKey(installed.ID, "schedules")
	r.poMCPTools(&server, scheduleToolsReady)
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured title", Instructions: "captured instructions", Cron: "0 0 1 1 *", TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath}), fixtureCommandKey("create"))
	request := scheduleRunRequest(r, saved.Id)
	accepted := loseManualScheduleReply(r, request, evidence)
	r.must(delivery.MCPServersReconnect, r.serverTarget(server), fixtureCommandKey("reconnect"))
	r.poMCPTools(&server, scheduleToolsReady)
	title, instructions := "edited title", "edited instructions"
	r.must(delivery.PluginsCall, scheduleUpdateRequest(r, testsupport.SchedulesUpdateV2Input{Id: saved.Id, ExpectedRevision: generatedNumber(t, strconv.FormatUint(generatedInteger(t, saved.Revision)+1, 10)), Title: &title, Instructions: &instructions}), fixtureCommandKey("edit-after-capture"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(&server, scheduleToolsReady)
	run := r.must(delivery.RunsGet, getRunRequest(t, r.api, accepted.RunId), "").(*protocol.RunDetail).Run
	if run.SessionID != accepted.SessionId {
		t.Fatalf("startup changed the accepted Run's Session: %+v", run)
	}
	session := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: accepted.SessionId}, "").(*protocol.SessionInfo)
	if session.Title != saved.Title {
		t.Fatalf("startup rewrote captured execution: %+v", session)
	}
	items, err := r.api.query[*protocol.Page[protocol.Item]](t.Context(), "items.list", protocol.ListItemsRequest{SessionKey: session.Key(), RunID: accepted.RunId, Order: protocol.ItemOrderAsc})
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

func TestScheduleRunNowMissingReceiptRetainsUncertaintyWithoutCreatingRun(t *testing.T) {
	source, _ := probeFirstParty(t, "schedules", messageFault{method: testsupport.SchedulesRunNowV2Method, mode: "request"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := new(installedServerKey(installed.ID, "schedules"))
	r.poMCPTools(server, scheduleToolsReady)
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured", Instructions: "inspect", Cron: "0 0 1 1 *", TimeZone: "UTC"}), fixtureCommandKey("create"))
	request := scheduleRunRequest(r, saved.Id)
	options := protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("missing-receipt")}
	if outcome := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, options); outcome.Failure == nil {
		t.Fatal("withheld manual request appeared successful")
	}
	r.must(delivery.MCPServersReconnect, r.serverTarget(*server), fixtureCommandKey("reconnect"))
	r.poMCPTools(server, scheduleToolsReady)
	if outcome := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, options); !errors.Is(outcome.Failure, plugin.ErrCommandUnconfirmed) {
		t.Fatalf("missing receipt became permission to dispatch: %v", outcome.Failure)
	}
	sessions := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.SessionCard])
	if len(sessions.Data) != 0 {
		t.Fatal("receipt reconciliation originated a Run")
	}
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || page.Rows[0].Revision != saved.Revision {
		t.Fatal("missing receipt advanced the definition")
	}
}

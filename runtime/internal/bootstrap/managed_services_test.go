package bootstrap

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framehost "github.com/Tangerg/frame/sdk/go/host"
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
		return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, nil)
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
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "schedules"}
	r.poMCPTools(server, scheduleToolsReady)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	subscription := r.Endpoint().Invoke(ctx, delivery.RuntimeSubscribe, protocol.RuntimeSubscribeRequest{Topics: []protocol.RuntimeTopic{protocol.TopicPluginDataChanged}}, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if subscription.Failure != nil {
		t.Fatal(subscription.Failure)
	}
	changed := make(chan error, 1)
	go func() {
		for event, err := range subscription.Events {
			if err != nil {
				changed <- err
				return
			}
			if event.(protocol.RuntimeEvent).Type == protocol.RuntimePluginDataChanged {
				changed <- nil
				return
			}
		}
		changed <- errors.New("schedule subscription ended before invalidation")
	}()
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Schedule from model"}, "session").(*protocol.Session)
	r.runText(session.ID, "Create a recurring progress inspection.", "schedule-tool-start")
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || page.Rows[0].Title != "model-owned schedule" {
		t.Fatalf("model Tool did not reach the human fact owner: %+v", page.Rows)
	}
	select {
	case err := <-changed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("model Tool left human Schedule reads stale")
	}
}

func TestMemoryServiceHasOneSelectedOwnerAndReenableRetainsItsPrivateFacts(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	source := filepath.Join(firstPartyPackages, "memory")
	first := poMCPActivate(r, source)
	server := func(id string) *protocol.MCPServerID {
		return &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: id}, Name: "memory"}
	}
	r.poMCPTools(server(first.ID), memoryToolsReady)
	invalid := r.selectedRequest("memory", memorycontract.CapabilityJSON, memorycontract.MaintainV2Method, memorycontract.MaintainV2Input{
		Compacted: true, SessionId: "unparsed session", Project: cfg.defaultWorkspacePath,
		Conversation: &memorycontract.Conversation{MessageCount: generatedNumber(t, "4"), Transcript: "captured conversation"},
	})
	requireReplayablePluginRefusal(t, r, invalid, pluginsdk.InvalidInputCode)
	fact := mustMemoryAdd(r, memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "owned fact"}), "fact")
	second := r.installAndInspect(source, "second-install")

	enabled := r.invoke(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: second.ID, Enabled: true}, "second-enable")
	if enabled.Failure != nil || !enabled.Value.(*protocol.PluginEnablement).Enabled {
		t.Fatalf("second candidate was not enabled: %v", enabled.Failure)
	}
	choices := r.must(delivery.PluginsListProviders, struct{}{}, "").(*protocol.List[protocol.PluginProviderSelection])
	if len(choices.Data) != 1 || choices.Data[0].InstallationID != first.ID {
		t.Fatalf("enabling another candidate changed the owner: %+v", choices.Data)
	}
	reused := r.invoke(delivery.PluginsCall, memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "different fact"}), "fact")
	if !errors.Is(reused.Failure, protocol.ErrIdempotencyConflict) {
		t.Fatalf("private command identity conflict=%v", reused.Failure)
	}
	query := memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser}
	list := r.selectedRequest("memory", memorycontract.CapabilityJSON, memorycontract.ListV3Method, query)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: first.ID, Enabled: false}, "disable")
	if result := r.invoke(delivery.PluginsCall, list, ""); !errors.Is(result.Failure, protocol.ErrPluginDisabled) {
		t.Fatalf("query against disabled owner: %v", result.Failure)
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: first.ID, Enabled: true}, "reenable")
	r.poMCPTools(server(first.ID), memoryToolsReady)
	other := mustMemoryAdd(r, memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "second fact"}), "other")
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
	id := list.Route.InstallationID
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: id, Enabled: false}, "withdraw-owner")
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	if err := r.framework.WaitRetired(ctx, framehost.InstallationID(id)); err != nil {
		t.Fatalf("retire disabled backend before uninstall: %v", err)
	}
	r.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: id}, "uninstall-owner")
	if result := r.invoke(delivery.PluginsCall, list, ""); !errors.Is(result.Failure, protocol.ErrPluginNotFound) {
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
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "schedules"}
	r.poMCPTools(server, scheduleToolsReady)
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured title", Instructions: "captured instructions", Cron: "0 * * * *", TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath}), "create")
	request := scheduleRunRequest(r, saved.Id)
	accepted := readScheduleRun(r, request, "manual")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-schedules")
	waitForProtocolRunTerminal(t, t.Context(), r.api, accepted.RunId)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "reenable-schedules")
	r.poMCPTools(server, scheduleToolsReady)
	replay := readScheduleRun(r, request, "manual")
	if *replay != *accepted {
		t.Fatal("manual replay opened another Run")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server, scheduleToolsReady)
	replay = readScheduleRun(r, request, "manual")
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
	list := r.selectedRequest("schedules", testsupport.SchedulesCapabilityJSON, testsupport.SchedulesListV2Method, testsupport.SchedulesListV2Input{})
	requirePrivateDataAfterUninstall(r, cfg, list, "schedules.db")
}

func TestMemoryCommittedReplyLossReplaysFromItsSingleOwner(t *testing.T) {
	source, evidence := probeFirstParty(t, "memory", messageFault{method: "flame.memory/add.v3", mode: "response"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	if len(installed.Selected.Diagnostics) != 0 {
		t.Fatalf("response-loss fixture admission=%+v", installed.Selected.Diagnostics)
	}
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "memory"}
	r.poMCPTools(&server, memoryToolsReady)
	changed := managedServiceChange(t, r, protocol.TopicPluginDataChanged)
	request := memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "committed before transport loss"})
	lost := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{IdempotencyKey: "lost", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if lost.Failure == nil {
		t.Fatal("withheld reply appeared successful")
	}
	if _, err := os.Stat(evidence); err != nil {
		t.Fatalf("backend did not commit before response loss: %v", err)
	}
	requireManagedServiceChange(t, changed)
	installed = stageCommandReplacement(t, r, installed, source)
	assertUnresolvedInstallationIsHeld(t, r, installed)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-memory")
	r = reopenPluginRuntime(t, r, &cfg)
	assertUnresolvedInstallationIsHeld(t, r, installed)
	pending := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{IdempotencyKey: "lost", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if !errors.Is(pending.Failure, protocol.ErrInternalError) {
		t.Fatalf("disabled original command became a definite result: %v", pending.Failure)
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "reenable-memory")
	r.poMCPTools(&server, memoryToolsReady)
	replay := mustMemoryAdd(r, request, "lost")
	page := readMemoryPage(r, memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser})
	if len(page.Rows) != 1 || generatedJSON(t, page.Rows[0]) != generatedJSON(t, replay) {
		t.Fatalf("lost reply replay repeated the mutation=%+v", page.Rows)
	}
	r.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{
		InstallationID: installed.ID, Digest: installed.Selected.Digest,
		ServerChanges: map[string]protocol.PluginComponentChange{server.Name: protocol.PluginComponentDisable},
	}, "configure-after-receipt")
}

func assertUnresolvedInstallationIsHeld(t *testing.T, r *poMCPRuntime, installed *protocol.PluginInstallation) {
	t.Helper()
	if len(installed.Selected.Servers) == 0 {
		t.Fatal("command fixture has no declared backend")
	}
	unchanged := protocol.ConfigurePluginRequest{InstallationID: installed.ID, Digest: installed.Selected.Digest}
	result := r.Endpoint().Invoke(t.Context(), delivery.PluginsConfigure, unchanged, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if result.Failure != nil {
		t.Fatalf("unchanged configuration replaced the retained binding: %v", result.Failure)
	}
	server := installed.Selected.Servers[0].Name
	change := protocol.PluginComponentDisable
	if slices.Contains(installed.DisabledServers, server) {
		change = protocol.PluginComponentEnable
	}
	for _, action := range []struct {
		method delivery.Name
		input  any
	}{
		{delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: installed.ID}},
		{delivery.PluginsConfigure, protocol.ConfigurePluginRequest{InstallationID: installed.ID, Digest: installed.Selected.Digest, ServerChanges: map[string]protocol.PluginComponentChange{server: change}}},
	} {
		result := r.Endpoint().Invoke(t.Context(), action.method, action.input, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
		if !errors.Is(result.Failure, protocol.ErrPluginInUse) {
			t.Fatalf("unresolved command did not pin its installation for %s: %v", action.method, result.Failure)
		}
	}
	if installed.Staged != nil {
		result := r.Endpoint().Invoke(t.Context(), delivery.PluginsSelect, protocol.PluginReleaseRef{InstallationID: installed.ID, Digest: installed.Staged.Digest}, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
		if !errors.Is(result.Failure, protocol.ErrPluginInUse) {
			t.Fatalf("unresolved command did not pin its release: %v", result.Failure)
		}
	}
}

func managedServiceChange(t *testing.T, r *poMCPRuntime, topic protocol.RuntimeTopic) <-chan error {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	subscription := r.Endpoint().Invoke(ctx, delivery.RuntimeSubscribe, protocol.RuntimeSubscribeRequest{Topics: []protocol.RuntimeTopic{topic}}, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if subscription.Failure != nil {
		t.Fatal(subscription.Failure)
	}
	changed := make(chan error, 1)
	go func() {
		for event, err := range subscription.Events {
			if err != nil {
				changed <- err
				return
			}
			value := event.(protocol.RuntimeEvent)
			if topic == protocol.TopicPluginDataChanged && value.Type == protocol.RuntimePluginDataChanged {
				changed <- nil
				return
			}
		}
		changed <- errors.New("service subscription ended before invalidation")
	}()
	return changed
}

func requireManagedServiceChange(t *testing.T, changed <-chan error) {
	t.Helper()
	select {
	case err := <-changed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("committed reply loss left human reads stale")
	}
}

func TestScheduleLostCreateReplyReplaysAfterRevocationAndRestart(t *testing.T) {
	source, evidence := probeFirstParty(t, "schedules", messageFault{method: testsupport.SchedulesCreateV2Method, mode: "response"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "schedules"}
	r.poMCPTools(server, scheduleToolsReady)
	changed := managedServiceChange(t, r, protocol.TopicPluginDataChanged)
	request := scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured schedule", Instructions: "inspect captured work", Cron: "0 0 1 1 *", TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath})
	lost := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{IdempotencyKey: "lost-create", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if lost.Failure == nil {
		t.Fatal("withheld create reply appeared successful")
	}
	requireManagedServiceChange(t, changed)
	raw, err := os.ReadFile(evidence)
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		Response struct {
			Result jsontext.Value `json:"result"`
		} `json:"response"`
	}
	if err := json.Unmarshal(raw, &captured); err != nil {
		t.Fatal(err)
	}
	var committed testsupport.SchedulesCreateV2Output
	err = json.Unmarshal(captured.Response.Result, &committed)
	if err != nil {
		t.Fatalf("create did not commit before response loss: %v", err)
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable")
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "reenable")
	r.poMCPTools(server, scheduleToolsReady)
	replay := readScheduleCreate(r, request, "lost-create")
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || generatedJSON(t, page.Rows[0]) != generatedJSON(t, replay) || replay.Id != committed.Id {
		t.Fatalf("lost create repeated mutation: %+v", page.Rows)
	}
}

func TestScheduleRunNowReplyLossRetainsAcceptanceAfterRestartAndSessionDeletion(t *testing.T) {
	source, evidence := probeFirstParty(t, "schedules", messageFault{method: testsupport.SchedulesRunNowV2Method, mode: "response"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "schedules"}
	r.poMCPTools(server, scheduleToolsReady)
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured title", Instructions: "captured instructions", Cron: "0 0 1 1 *", TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath}), "create")
	request := scheduleRunRequest(r, saved.Id)
	lost := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{IdempotencyKey: "lost-manual", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if lost.Failure == nil {
		t.Fatal("withheld manual result appeared successful")
	}
	raw, err := os.ReadFile(evidence)
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		Response struct {
			Result jsontext.Value `json:"result"`
		} `json:"response"`
	}
	if err := json.Unmarshal(raw, &captured); err != nil {
		t.Fatal(err)
	}
	var accepted testsupport.SchedulesRunNowV2Output
	err = json.Unmarshal(captured.Response.Result, &accepted)
	if err != nil {
		t.Fatalf("manual acceptance did not commit before response loss: %v", err)
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable")
	waitForProtocolRunTerminal(t, t.Context(), r.api, accepted.RunId)
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.SessionsDelete, protocol.DeleteSessionRequest{SessionID: accepted.SessionId}, "delete-accepted")
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "reenable")
	r.poMCPTools(server, scheduleToolsReady)
	for range 2 {
		replay := readScheduleRun(r, request, "lost-manual")
		if *replay != accepted {
			t.Fatalf("manual replay changed acceptance: %+v", replay)
		}
	}
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || generatedInteger(t, page.Rows[0].Revision) != generatedInteger(t, saved.Revision)+1 {
		t.Fatalf("manual replay advanced definition: %+v", page.Rows)
	}
	sessions := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.Session])
	if len(sessions.Data) != 0 {
		t.Fatal("retired acceptance recreated its Session")
	}
}

func TestScheduleLostRunNowReplyRetainsCapturedWorkOnStartup(t *testing.T) {
	source, evidence := probeFirstParty(t, "schedules", messageFault{method: testsupport.SchedulesRunNowV2Method, mode: "response"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "schedules"}
	r.poMCPTools(&server, scheduleToolsReady)
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured title", Instructions: "captured instructions", Cron: "0 0 1 1 *", TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath}), "create")
	request := scheduleRunRequest(r, saved.Id)
	lost := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{IdempotencyKey: "lost-manual", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if lost.Failure == nil {
		t.Fatal("withheld manual reply appeared successful")
	}
	raw, err := os.ReadFile(evidence)
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		Response struct {
			Result jsontext.Value `json:"result"`
		} `json:"response"`
	}
	if err := json.Unmarshal(raw, &captured); err != nil {
		t.Fatal(err)
	}
	var pending testsupport.SchedulesRunNowV2Output
	err = json.Unmarshal(captured.Response.Result, &pending)
	if err != nil {
		t.Fatalf("manual acceptance did not commit: %v", err)
	}
	r.must(delivery.MCPServersReconnect, protocol.MCPServerRequest{Server: server}, "reconnect")
	r.poMCPTools(&server, scheduleToolsReady)
	title, instructions := "edited title", "edited instructions"
	r.must(delivery.PluginsCall, scheduleUpdateRequest(r, testsupport.SchedulesUpdateV2Input{Id: saved.Id, ExpectedRevision: generatedNumber(t, strconv.FormatUint(generatedInteger(t, saved.Revision)+1, 10)), Title: &title, Instructions: &instructions}), "edit-after-capture")
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(&server, scheduleToolsReady)
	workerCtx, cancelWorkers := context.WithCancel(t.Context())
	joins := r.application.startWorkers(workerCtx)
	t.Cleanup(func() { cancelWorkers(); <-joins })
	deadline := time.Now().Add(lifecycleWaitBudget(t))
	for {
		result := r.Endpoint().Invoke(t.Context(), delivery.RunsGet, protocol.GetRunRequest{RunID: pending.RunId}, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
		if result.Failure == nil {
			break
		}
		if !errors.Is(result.Failure, protocol.ErrRunNotFound) || time.Now().After(deadline) {
			t.Fatalf("startup did not recover private pending work: %v", result.Failure)
		}
		time.Sleep(10 * time.Millisecond)
	}
	session := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: pending.SessionId}, "").(*protocol.Session)
	if session.Title != saved.Title {
		t.Fatalf("startup rewrote captured execution: %+v", session)
	}
	trajectory := r.must(delivery.SessionsTrajectory, protocol.ListSessionTrajectoryRequest{SessionID: pending.SessionId}, "").(*protocol.Page[protocol.TrajectoryEntry])
	capturedInput := false
	for _, entry := range trajectory.Data {
		if entry.Item == nil || entry.Item.Type != protocol.ItemTypeUserMessage {
			continue
		}
		if len(entry.Item.Input) != 1 || entry.Item.Input[0].Text != saved.Instructions {
			t.Fatalf("startup replaced captured instructions: %+v", entry.Item.Input)
		}
		capturedInput = true
	}
	if !capturedInput {
		t.Fatal("startup opening omitted captured instructions")
	}
	replay := readScheduleRun(r, request, "lost-manual")
	if replay.RunId != pending.RunId || replay.SessionId != pending.SessionId {
		t.Fatalf("startup recovery repeated admission: %+v", replay)
	}
	sessions := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.Session])
	if len(sessions.Data) != 1 {
		t.Fatalf("startup recovery created extra Sessions: %+v", sessions.Data)
	}
}

func TestScheduleRunNowMissingReceiptRetainsUncertaintyWithoutCreatingRun(t *testing.T) {
	source, _ := probeFirstParty(t, "schedules", messageFault{method: testsupport.SchedulesRunNowV2Method, mode: "request"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "schedules"}
	r.poMCPTools(server, scheduleToolsReady)
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Enabled: true, Title: "captured", Instructions: "inspect", Cron: "0 0 1 1 *", TimeZone: "UTC"}), "create")
	request := scheduleRunRequest(r, saved.Id)
	options := protocol.CallMetadata{IdempotencyKey: "missing-receipt", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}}
	if outcome := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, options); outcome.Failure == nil {
		t.Fatal("withheld manual request appeared successful")
	}
	r.must(delivery.MCPServersReconnect, protocol.MCPServerRequest{Server: *server}, "reconnect")
	r.poMCPTools(server, scheduleToolsReady)
	if outcome := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, options); !errors.Is(outcome.Failure, plugin.ErrCommandUnconfirmed) {
		t.Fatalf("missing receipt became permission to dispatch: %v", outcome.Failure)
	}
	sessions := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.Session])
	if len(sessions.Data) != 0 {
		t.Fatal("receipt reconciliation originated a Run")
	}
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || page.Rows[0].Revision != saved.Revision {
		t.Fatal("missing receipt advanced the definition")
	}
}

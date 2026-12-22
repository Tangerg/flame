package bootstrap

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestReviewCommandWithoutRunRecoversItsOriginalOwnerAcrossReplacementAndRestart(t *testing.T) {
	source := reviewExamplePackage(t)
	evidence := probeBackend(t, source, messageFault{method: reviewUpdateMethod, mode: "response"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := installedServerKey(installed.ID, "reviews")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	request := reviewRequest(t, installed, reviewUpdateMethod, resolveReview)
	options := protocol.CommandOptions{IdempotencyKey: "original-review-command"}
	if result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, options); !errors.Is(result.Failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("lost response became a definite result: %+v", result)
	}
	expected, err := framevalue.ParseJSON(withheldResult[jsontext.Value](t, evidence))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(evidence); err != nil {
		t.Fatal(err)
	}
	commandID := operation.Identity(operation.Bind(t.Context(), cfg.stores.Idempotency.StoreIdentity().Scope(t.Context()), options.IdempotencyKey))
	original, found, err := cfg.stores.PluginCommands.Get(t.Context(), commandID)
	if err != nil || !found || original.Snapshot().Phase != plugin.CommandDispatched || original.Snapshot().Invocation.Origin != extension.Human {
		t.Fatalf("human command lost its pending owner: %+v, %t, %v", original, found, err)
	}
	installed = stageCommandReplacement(t, r, installed, source)
	assertUnresolvedInstallationIsHeld(t, r, installed, protocol.ErrEffectUnresolved)
	replacement := r.installAndInspect(reviewExamplePackage(t), fixtureCommandKey("install-replacement"))
	r.must(delivery.PluginsSetEnablement, r.enablement(replacement.ID, true), fixtureCommandKey("enable-replacement"))
	replacement = r.pluginInstallation(replacement.ID)
	replacementServer := installedServerKey(replacement.ID, "reviews")
	r.poMCPTools(&replacementServer, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable-original"))
	r = reopenPluginRuntime(t, r, &cfg)
	assertUnresolvedInstallationIsHeld(t, r, installed, protocol.ErrEffectUnresolved)
	restored, found, err := cfg.stores.PluginCommands.Get(t.Context(), commandID)
	if err != nil || !found || !reflect.DeepEqual(restored.Snapshot(), original.Snapshot()) {
		t.Fatalf("restart changed the original pending binding: %+v, %t, %v", restored, found, err)
	}
	lookup := protocol.GetCommandRequest{Key: options.IdempotencyKey}
	observe := func(want protocol.DecisionState) *protocol.Receipt {
		t.Helper()
		evidence := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: lookup.Key, IncludeResult: new(false)}, "").(*protocol.CommandLookup)
		if evidence.State != "accepted" || evidence.Outcome != want || evidence.Receipt == nil || evidence.Receipt.Operation != reviewUpdateMethod ||
			evidence.Decision != nil || evidence.Body == nil || evidence.Body.State != "notRequested" {
			t.Fatalf("plugin command evidence = %+v, want %s without private payload", evidence, want)
		}
		captured := evidence.Receipt.Source
		if captured == nil || captured.InstallationID != request.Source.InstallationID || captured.Release != request.Source.Release ||
			captured.ContributionID != request.Source.ContributionID || captured.Contract == "" || captured.ContractDigest != original.Snapshot().Contract.Digest().String() {
			t.Fatalf("receipt lost its original provider after replacement: %+v", captured)
		}
		return evidence.Receipt
	}
	if result := r.Endpoint().Invoke(t.Context(), delivery.CommandsRetire, protocol.RetireCommandRequest{Key: lookup.Key}, protocol.CommandOptions{IdempotencyKey: "retirement-for-" + lookup.Key}); !errors.Is(result.Failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("dispatched command became eligible for retirement: %+v", result)
	}
	assertUnresolvedInstallationIsHeld(t, r, installed, protocol.ErrEffectUnresolved)

	firstReceipt := observe("done")
	hidden := r.must(delivery.CommandsGet, lookup, "").(*protocol.CommandLookup)
	if hidden.Outcome != "done" || hidden.Decision != nil || hidden.Body == nil || hidden.Body.State != "redacted" || !reflect.DeepEqual(firstReceipt, hidden.Receipt) {
		t.Fatalf("disabled provider exposed its body: %+v", hidden)
	}
	if _, err := os.Stat(evidence); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("route read dispatched backend work: %v", err)
	}
	if result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, options); !errors.Is(result.Failure, protocol.ErrPluginUnavailable) || errors.Is(result.Failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("disabled owner replayed the payload or reopened its terminal decision: %+v", result)
	}
	retargeted := reviewRequest(t, replacement, reviewUpdateMethod, resolveReview)
	if result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, retargeted, options); !errors.Is(result.Failure, protocol.ErrKeyConflict) {
		t.Fatalf("original identity adopted a replacement target: %+v", result)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("reenable-original"))
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })

	result := r.must(delivery.CommandsGet, lookup, "").(*protocol.CommandLookup)
	if result.Outcome != "done" || result.Decision == nil || !reflect.DeepEqual(firstReceipt, &result.Decision.Receipt) {
		t.Fatalf("receipt was not recovered: %+v", result)
	}
	var recovered protocol.PluginOutput
	if err := json.Unmarshal(result.Decision.Value, &recovered, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	actual, err := framevalue.ParseJSON([]byte(recovered.Output))
	if err != nil || actual != expected {
		t.Fatalf("receipt differs from the committed private result: %+v, %v", recovered, err)
	}
	if _, err := os.Stat(evidence); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("receipt recovery redispatched the mutation: %v", err)
	}
	if !reflect.DeepEqual(firstReceipt, observe("done")) {
		t.Fatal("observing the provider result replaced the original receipt")
	}
	observed, found, err := cfg.stores.PluginCommands.Get(t.Context(), commandID)
	if err != nil || !found || observed.Snapshot().Phase != plugin.CommandSucceeded {
		t.Fatalf("original receipt did not settle its command: %+v, %t, %v", observed, found, err)
	}
	read := func(owner *installedFixture, revision int64, status string) {
		t.Helper()
		current := readReview(r, owner)
		if current.Revision != revision || current.Status != status {
			t.Fatalf("private owner advanced unexpectedly: %+v", current)
		}
	}
	read(installed, 2, "resolved")
	r.poMCPTools(&replacementServer, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	read(replacement, 1, "open")
	runs := r.must(delivery.RunsList, protocol.ListRunsRequest{}, "").(*protocol.Page[protocol.Run])
	if len(runs.Data) != 0 {
		t.Fatalf("human recovery manufactured a Run: %+v", runs.Data)
	}
	r.must(delivery.PluginsSelect, selectStaged(r.installation(installed.ID)), fixtureCommandKey("select-after-receipt"))
}

func TestReviewToolRecoversCommittedReplyBeforeContinuingAfterResponseLoss(t *testing.T) {
	source := reviewExamplePackage(t)
	evidencePath := probeBackend(t, source, messageFault{method: "call", tool: "update_review", mode: "response"})
	var modelCalls atomic.Int32
	var observed atomic.Value
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("review"), nil
		}
		modelCalls.Add(1)
		conversation := withoutDeferredCatalog(request)
		for _, part := range conversation[len(conversation)-1].Parts {
			if result := part.ToolResult; result != nil && result.Name == "reviews_update_review" {
				text, ok := result.Output.Text()
				if result.IsError || !ok {
					return nil, errors.New("expected the committed review result")
				}
				observed.Store(text)
				return completedTextResponse("review updated"), nil
			}
		}
		call := loadToolsCall("provider-reused", "reviews_update_review")
		for _, definition := range request.Tools {
			if definition.Name == "reviews_update_review" {
				call.Name, call.Arguments = definition.Name, `{"id":"example-review","expected_revision":1,"status":"resolved"}`
			}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	runtime := poMCPOpen(t, cfg)
	installed := poMCPActivate(runtime, source)
	server := installedServerKey(installed.ID, "reviews")
	runtime.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Lost review response"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	runID := runtime.runText(session.ID, "Resolve the inspected review", fixtureCommandKey("start"))
	request := runtime.reviewApproval(runID)
	accepted := runtime.respond(request, fixtureCommandKey("approved"))
	finished := runtime.must(delivery.RunsGet, getRunRequest(t, runtime.api, runID), "").(*protocol.RunDetail).Run
	if finished.Status != protocol.RunStatusFinished || finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed || len(finished.Outcome.Unresolved) != 0 {
		t.Fatalf("committed review was not recovered: %+v", finished)
	}
	items := runtime.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: getRunRequest(runtime.t, runtime.api, runID).SessionKey, RunID: runID, Order: protocol.ItemOrderAsc}, "").(*protocol.Page[protocol.Item])
	var updateCalls int
	for _, item := range items.Data {
		if item.Body.Tool != nil && item.Body.Tool.Name == "update_review" {
			updateCalls++
			if item.Body.Structured == nil || item.State != protocol.ItemSettled {
				t.Fatalf("recovered result missing from Tool history: %+v", item)
			}
		}
	}
	if updateCalls != 1 || modelCalls.Load() != 3 {
		t.Fatalf("review recovery duplicated or lost work: update calls=%d, model calls=%d", updateCalls, modelCalls.Load())
	}
	replayed := runtime.invoke(delivery.RunsRespond, request, fixtureCommandKey("approved"))
	if replayed.Failure != nil || replayed.Events != nil || !reflect.DeepEqual(accepted, replayed.Value) || modelCalls.Load() != 3 {
		t.Fatal("command replay replaced the recovered execution")
	}
	runtime.close()
	if err := cfg.stores.Close(); err != nil {
		t.Fatal(err)
	}

	encoded, err := os.ReadFile(evidencePath)
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		DataDirectory string `json:"dataDirectory"`
		Request       struct {
			Params struct {
				CommandID  string               `json:"commandID"`
				Invocation framecall.Invocation `json:"invocation"`
			} `json:"params"`
		} `json:"request"`
		Response struct {
			Result pluginsdk.ToolResult `json:"result"`
		} `json:"response"`
	}
	if err := json.Unmarshal(encoded, &evidence); err != nil {
		t.Fatal(err)
	}
	invocation := evidence.Request.Params.Invocation
	if invocation.Origin != extension.Model || invocation.Parent == "" || invocation.Target.Scope != extension.ScopeInstallation {
		t.Fatalf("calling-owner evidence was lost: %+v", invocation)
	}
	if invocation.ID == "" || invocation.ID == "provider-reused" || evidence.Request.Params.CommandID == "" || evidence.Response.Result.FailureKind != "" {
		t.Fatalf("probe did not witness the canonical committed invocation: %s", encoded)
	}
	if committed, ok := evidence.Response.Result.Output.Text(); !ok || observed.Load() != committed {
		t.Fatalf("model saw %v, want the original withheld result %q", observed.Load(), committed)
	}
	dataRoot, err := filepath.EvalSymlinks(cfg.stores.DataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	backendData, err := filepath.EvalSymlinks(evidence.DataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(dataRoot, backendData)
	if err != nil || !filepath.IsLocal(relative) || relative == "." {
		t.Fatal("backend data escaped the isolated Runtime")
	}
	cfg.stores = openTestStores(t, cfg.stores.DataDirectory)
	runtime = poMCPOpen(t, cfg)
	restored := runtime.must(delivery.RunsGet, getRunRequest(t, runtime.api, runID), "").(*protocol.RunDetail).Run
	if !reflect.DeepEqual(restored.Outcome, finished.Outcome) || modelCalls.Load() != 3 {
		t.Fatalf("restart changed the recovered outcome: %+v", restored)
	}
	if current := readReview(runtime, installed); current.Revision != 2 || current.Status != "resolved" {
		t.Fatalf("the lost update did not commit exactly once: %+v", current)
	}
}

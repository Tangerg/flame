package bootstrap

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"iter"
	"os"
	"os/exec"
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
	method := "io.github.tangerg.flame.examples/reviews.update"
	evidence := filepath.Join(t.TempDir(), "committed.json")
	build := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-ldflags=-s -w", "-o", filepath.Join(source, "bin", "response-loss"), "./testdata/managed-message-loss")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build response-loss fixture: %s, %v", output, err)
	}
	replaceManagedBackend(t, source, map[string]any{"id": "reviews", "runtime": "native", "entry": "bin/response-loss", "args": []string{evidence, "./bin/reviews", method, "", "response"}})
	authorPluginPackage(t, source)
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "reviews"}
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	contribution := installed.Selected.Contributions[0]
	request := protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: installed.ID,
			Digest:         installed.Selected.Digest,
			Contribution:   contribution.ID,
			Contract:       contribution.Contract,
			Method:         method,
			Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
		},
		Input: `{"id":"example-review","expectedRevision":1,"status":"resolved"}`,
	}
	options := protocol.CallMetadata{IdempotencyKey: "original-review-command", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}}
	if result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, options); !errors.Is(result.Failure, protocol.ErrInternalError) {
		t.Fatalf("lost response became a definite result: %+v", result)
	}
	encoded, err := os.ReadFile(evidence)
	if err != nil {
		t.Fatalf("backend did not commit before response loss: %v", err)
	}
	var captured struct {
		Response struct {
			Result jsontext.Value `json:"result"`
		} `json:"response"`
	}
	if err := json.Unmarshal(encoded, &captured); err != nil {
		t.Fatal(err)
	}
	expected, err := framevalue.ParseJSON(captured.Response.Result)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(evidence); err != nil {
		t.Fatal(err)
	}
	commandID := operation.Identity(operation.Bind(t.Context(), cfg.stores.Idempotency.Namespace().String(), options.IdempotencyKey))
	original, found, err := cfg.stores.PluginCommands.Get(t.Context(), commandID)
	if err != nil || !found || original.Snapshot().Phase != plugin.CommandDispatched || original.Snapshot().Invocation.Origin != extension.Human {
		t.Fatalf("human command lost its pending owner: %+v, %t, %v", original, found, err)
	}
	installed = stageCommandReplacement(t, r, installed, source)
	assertUnresolvedInstallationIsHeld(t, r, installed)
	replacement := r.installAndInspect(reviewExamplePackage(t), "install-replacement")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: replacement.ID, Enabled: true}, "enable-replacement")
	replacement = r.pluginInstallation(replacement.ID)
	replacementServer := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: replacement.ID}, Name: "reviews"}
	r.poMCPTools(&replacementServer, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-original")
	r = reopenPluginRuntime(t, r, &cfg)
	assertUnresolvedInstallationIsHeld(t, r, installed)
	restored, found, err := cfg.stores.PluginCommands.Get(t.Context(), commandID)
	if err != nil || !found || !reflect.DeepEqual(restored.Snapshot(), original.Snapshot()) {
		t.Fatalf("restart changed the original pending binding: %+v, %t, %v", restored, found, err)
	}
	lookup := protocol.PluginCommandRequest{Namespace: cfg.stores.Idempotency.Namespace().String(), Key: options.IdempotencyKey}
	if result := r.Endpoint().Invoke(t.Context(), delivery.PluginsRetireCommand, lookup, protocol.CallMetadata{}); !errors.Is(result.Failure, protocol.ErrInternalError) {
		t.Fatalf("dispatched command became eligible for retirement: %+v", result)
	}
	assertUnresolvedInstallationIsHeld(t, r, installed)
	routed := r.must(delivery.PluginsGetCommand, lookup, "").(*protocol.CallPluginRequest)
	admittedRequest := request
	admittedRequest.Input = string(original.Snapshot().Input.Bytes())
	if !reflect.DeepEqual(*routed, admittedRequest) {
		t.Fatalf("public restart lookup changed original request: %+v", routed)
	}
	otherStore := lookup
	otherStore.Namespace = "idp_00000000000000000000000000000000"
	if result := r.Endpoint().Invoke(t.Context(), delivery.PluginsGetCommand, otherStore, protocol.CallMetadata{}); !errors.Is(result.Failure, protocol.ErrIdempotencyStoreMismatch) {
		t.Fatalf("public route lookup crossed store identity: %+v", result)
	}
	if _, err := os.Stat(evidence); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("route read dispatched backend work: %v", err)
	}
	if result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, options); !errors.Is(result.Failure, protocol.ErrInternalError) {
		t.Fatalf("disabled owner settled an unconfirmed command: %+v", result)
	}
	retargeted := request
	retargeted.Route.InstallationID, retargeted.Route.Digest, retargeted.Route.Target.Reference = replacement.ID, replacement.Selected.Digest, replacement.ID
	if result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, retargeted, options); !errors.Is(result.Failure, protocol.ErrIdempotencyConflict) {
		t.Fatalf("original identity adopted a replacement target: %+v", result)
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "reenable-original")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	recovered := r.must(delivery.PluginsCall, request, options.IdempotencyKey).(*protocol.CallPluginResponse)
	actual, err := framevalue.ParseJSON([]byte(recovered.Output))
	if err != nil || recovered.Failure != nil || actual != expected {
		t.Fatalf("receipt differs from the committed private result: %+v, %v", recovered, err)
	}
	if _, err := os.Stat(evidence); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("receipt recovery redispatched the mutation: %v", err)
	}
	observed, found, err := cfg.stores.PluginCommands.Get(t.Context(), commandID)
	if err != nil || !found || observed.Snapshot().Phase != plugin.CommandObserved {
		t.Fatalf("original receipt did not settle its command: %+v, %t, %v", observed, found, err)
	}
	read := func(owner *protocol.PluginInstallation, revision int64, status string) {
		t.Helper()
		query := request
		query.Route.InstallationID, query.Route.Digest, query.Route.Target.Reference = owner.ID, owner.Selected.Digest, owner.ID
		query.Route.Method, query.Input = "io.github.tangerg.flame.examples/reviews.list", `{}`
		reply := r.must(delivery.PluginsCall, query, "").(*protocol.CallPluginResponse)
		var page struct {
			Reviews []struct {
				Revision int64  `json:"revision"`
				Status   string `json:"status"`
			} `json:"reviews"`
		}
		if err := json.Unmarshal([]byte(reply.Output), &page); err != nil || reply.Failure != nil || len(page.Reviews) != 1 || page.Reviews[0].Revision != revision || page.Reviews[0].Status != status {
			t.Fatalf("private owner advanced unexpectedly: %+v, %v", reply, err)
		}
	}
	read(installed, 2, "resolved")
	r.poMCPTools(&replacementServer, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	read(replacement, 1, "open")
	runs := r.must(delivery.RunsList, protocol.ListRunsRequest{}, "").(*protocol.Page[protocol.RunRef])
	if len(runs.Data) != 0 {
		t.Fatalf("human recovery manufactured a Run: %+v", runs.Data)
	}
	r.must(delivery.PluginsSelect, protocol.PluginReleaseRef{InstallationID: installed.ID, Digest: installed.Staged.Digest}, "select-after-receipt")
}

func TestReviewToolRecoversCommittedReplyBeforeContinuingAfterResponseLoss(t *testing.T) {
	source := reviewExamplePackage(t)
	evidencePath := filepath.Join(t.TempDir(), "lost-response.json")
	build := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-ldflags=-s -w", "-o", filepath.Join(source, "bin", "response-loss"), "./testdata/managed-message-loss")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build transport probe: %s, %v", output, err)
	}
	replaceManagedBackend(t, source, map[string]any{"id": "reviews", "runtime": "native", "entry": "bin/response-loss", "args": []string{evidencePath, "./bin/reviews", "call", "update_review", "response"}})
	authorPluginPackage(t, source)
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
		return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	runtime := poMCPOpen(t, cfg)
	installed := poMCPActivate(runtime, source)
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "reviews"}
	runtime.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Lost review response"}, "session").(*protocol.Session)
	invoke := func(method delivery.Name, request any, key string) protocol.OperationResult {
		t.Helper()
		result := runtime.Endpoint().Invoke(t.Context(), method, request, protocol.CallMetadata{
			IdempotencyKey: key,
			RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version), ClientCapabilities: &protocol.ClientCapabilities{
				InterruptTypes: []protocol.InterruptType{protocol.InterruptApproval},
			}},
		})
		if result.Failure != nil {
			t.Fatalf("%s: %v", method, result.Failure)
		}
		return result
	}
	drain := func(result protocol.OperationResult) {
		t.Helper()
		events := iter.Seq2[protocol.RunEvent, error](func(yield func(protocol.RunEvent, error) bool) {
			for event, err := range result.Events {
				if err != nil {
					t.Errorf("event stream: %v", err)
					return
				}
				if !yield(event.(protocol.RunEvent), nil) {
					return
				}
			}
		})
		waitForRunEvents(t, collectRunEvents(events), "lost review response")
	}
	started := invoke(delivery.RunsStart, protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Resolve the inspected review"}}}, "start")
	drain(started)
	runID := started.Value.(*protocol.StartRunResponse).RunID
	pending := invoke(delivery.InterruptsList, protocol.ListInterruptsRequest{RootRunID: runID}, "").Value.(*protocol.Page[protocol.PendingInterruptSet])
	if len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 || pending.Data[0].Interrupts[0].Type != protocol.InterruptApproval {
		t.Fatalf("approval = %+v", pending.Data)
	}
	request := protocol.ResumeRunRequest{RunID: runID, Responses: []protocol.InterruptResponse{{ItemID: pending.Data[0].Interrupts[0].ItemID, Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalApprove}}}}
	accepted := invoke(delivery.RunsResume, request, "approved")
	drain(accepted)
	finished := runtime.must(delivery.RunsGet, protocol.GetRunRequest{RunID: runID}, "").(*protocol.RunRef)
	if finished.Status != protocol.RunStatusFinished || finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed || len(finished.Outcome.UnresolvedEffects) != 0 {
		t.Fatalf("committed review was not recovered: %+v", finished)
	}
	items := runtime.must(delivery.ItemsList, protocol.ListItemsRequest{Scope: protocol.ItemListScope{Type: protocol.ItemScopeRun, RunID: runID}}, "").(*protocol.ListItemsResponse)
	var updateCalls int
	for _, item := range items.Data {
		if item.Tool != nil && item.Tool.Name == "reviews_update_review" {
			updateCalls++
			if item.Tool.Result == nil || item.Status != protocol.ItemStatusCompleted {
				t.Fatalf("recovered result missing from Tool history: %+v", item)
			}
		}
	}
	if updateCalls != 1 || modelCalls.Load() != 3 {
		t.Fatalf("review recovery duplicated or lost work: update calls=%d, model calls=%d", updateCalls, modelCalls.Load())
	}
	replayed := invoke(delivery.RunsResume, request, "approved")
	if !reflect.DeepEqual(accepted.Value, replayed.Value) || modelCalls.Load() != 3 {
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
	restored := runtime.must(delivery.RunsGet, protocol.GetRunRequest{RunID: runID}, "").(*protocol.RunRef)
	if !reflect.DeepEqual(restored.Outcome, finished.Outcome) || modelCalls.Load() != 3 {
		t.Fatalf("restart changed the recovered outcome: %+v", restored)
	}
	contribution := installed.Selected.Contributions[0]
	read := protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: installed.ID, Digest: installed.Selected.Digest, Contribution: contribution.ID, Contract: contribution.Contract,
			Method: "io.github.tangerg.flame.examples/reviews.list",
			Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
		},
		Input: `{}`,
	}
	reply := runtime.must(delivery.PluginsCall, read, "").(*protocol.CallPluginResponse)
	var current struct {
		Reviews []struct {
			Revision int64  `json:"revision"`
			Status   string `json:"status"`
		} `json:"reviews"`
	}
	if err := json.Unmarshal([]byte(reply.Output), &current); err != nil || reply.Failure != nil || len(current.Reviews) != 1 || current.Reviews[0].Revision != 2 || current.Reviews[0].Status != "resolved" {
		t.Fatalf("the lost update did not commit exactly once: %+v, %v", reply, err)
	}
}

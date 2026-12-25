package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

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
	if finished.Status != protocol.RunStatusFinished || finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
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

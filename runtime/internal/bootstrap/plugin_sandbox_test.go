//go:build darwin

package bootstrap

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestSandboxExecutionRequiresTheHostAndRetainsTheRunResult(t *testing.T) {
	var name atomic.Value
	name.Store("")
	var toolResult atomic.Value
	toolResult.Store("")
	var observed atomic.Bool
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("native sandbox fixture"), nil
		}
		target := name.Load().(string)
		for _, message := range request.Messages {
			for _, part := range message.Parts {
				if part.ToolResult != nil && part.ToolResult.Name == target {
					encoded, err := json.Marshal(part.ToolResult)
					if err != nil {
						t.Error(err)
					}
					toolResult.Store(string(encoded))
					var result struct {
						Status   string `json:"status"`
						ExitCode *int   `json:"exit_code"`
						Stdout   struct {
							Content string `json:"content"`
						} `json:"stdout"`
					}
					if err := json.Unmarshal(part.ToolResult.Output.Details, &result); err != nil {
						t.Error(err)
					}
					if !part.ToolResult.IsError && result.Status == "completed" && result.ExitCode != nil && *result.ExitCode == 0 && result.Stdout.Content == "native-model-result" {
						observed.Store(true)
					}
					return completedTextResponse("sandbox completed"), nil
				}
			}
		}
		call := loadToolsCall("discover-sandbox", target)
		for _, definition := range request.Tools {
			if definition.Name == target {
				call = chat.ToolCall{ID: "execute-native", Name: target, Arguments: `{"script":"printf native-model-result","timeout_millis":3000}`}
			}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	cfg.approvalMode = approval.ModeYolo
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "sandbox"))
	server := new(installedServerKey(installed.ID, "sandbox"))
	tools := r.poMCPTools(server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 })
	name.Store(tools[0].ModelName)
	makeRequest := installedCapabilityRequests(t, installed, "sandbox-operations")
	request := makeRequest(testsupport.SandboxExecuteV1Method, testsupport.SandboxExecuteV1Input{
		Script: "printf native-typed-result; exit 5", TimeoutMillis: generatedNumber(t, "3000"),
	})
	doc := r.must(delivery.PluginsContract, protocol.GetPluginContractRequest{Source: request.Source}, "").(*protocol.ContractDoc)
	operations := make(map[string]protocol.PluginOperation)
	for _, signature := range doc.Signatures {
		operations[signature.Operation.Name] = signature.Operation
	}
	reserved := operations[request.Operation]
	public := operations[testsupport.SandboxLimitsV2Method]
	if reserved.Audience != "host" || reserved.Callable || reserved.Budget.Reason != protocol.ErrAudienceForbidden.Code() || public.Audience != "professional" || !public.Callable {
		t.Fatalf("discovery disagrees with sandbox operation access: %+v", operations)
	}
	r.mustFail(delivery.PluginsCall, request, fixtureCommandKey("native-typed"), protocol.ErrAudienceForbidden)
	limits := pluginOutput[testsupport.SandboxLimitsV2Output](r, makeRequest(testsupport.SandboxLimitsV2Method, testsupport.SandboxLimitsV2Input{}), "")
	if !limits.Available || generatedInteger(t, limits.MaxTimeoutMillis) < 3000 {
		t.Fatalf("installed sandbox does not support the requested execution: %+v", limits)
	}
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Native scratch work"}}, fixtureCommandKey("sandbox-session")).(*protocol.SessionInfo)
	runID := r.runText(session.ID, "Execute the native sandbox fixture.", fixtureCommandKey("sandbox-run"))
	run := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
	if run.Outcome == nil || run.Outcome.Kind != runoutcome.Completed || !observed.Load() {
		t.Fatalf("core did not own the completed Tool Run: outcome=%+v observed=%v result=%s", run.Outcome, observed.Load(), toolResult.Load())
	}
	page := r.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: getRunRequest(r.t, r.api, runID).SessionKey, RunID: runID, Order: protocol.ItemOrderAsc}, "").(*protocol.Page[protocol.Item])
	var original protocol.Item
	for _, item := range page.Data {
		if item.Body.Tool != nil && item.Body.Tool.Name == tools[0].Name {
			original = item
		}
	}
	if original.Body.Tool == nil || !bytes.Contains(original.Body.Structured, []byte("native-model-result")) {
		t.Fatalf("Run %s did not retain its sandbox result: %+v", runID, original.Body.Tool)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	r.mustFail(delivery.PluginsCall, request, fixtureCommandKey("native-typed"), protocol.ErrAudienceForbidden)
	restored := r.must(delivery.ItemsGet, protocol.GetItemRequest{
		SessionKey: protocol.SessionKey{SessionID: session.ID, HistoryID: session.HistoryID}, ItemID: original.ID,
	}, "").(*protocol.Item)
	if restored.RunID != runID || restored.Body.Tool == nil || !bytes.Equal(restored.Body.Structured, original.Body.Structured) {
		t.Fatalf("restart changed original native result: %+v", restored)
	}
}

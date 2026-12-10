package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

func TestPluginAcceptanceApprovalStaleAfterReleaseChange(t *testing.T) {
	var executions atomic.Int32
	executable, err := toolcontract.NewFunc(toolcontract.FuncConfig{Name: "record", Description: "Record a review"}, func(_ context.Context, input struct {
		Value string `json:"value"`
	}) (string, error) {
		executions.Add(1)
		return input.Value, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reviews := backend.Unit{Name: "reviews", Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
		return backend.Prepared{ToolSummary: "Record code reviews.", Tools: []toolcontract.Tool{executable}}, nil
	}}
	var connections atomic.Int32
	address := listenTestBackend(t, func(ctx context.Context, connection net.Conn) {
		connections.Add(1)
		_ = backend.ServeChannel(ctx, connection, reviews)
	})

	var modelName atomic.Value
	modelName.Store("")
	var steps atomic.Int32
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("title"), nil
		}
		name := modelName.Load().(string)
		conversation := withoutDeferredCatalog(request)
		for _, part := range conversation[len(conversation)-1].Parts {
			if part.ToolResult != nil && part.ToolResult.Name == name {
				return completedTextResponse("recorded"), nil
			}
		}
		step := steps.Add(1)
		if step > 32 {
			return nil, errors.New("scripted model did not converge")
		}
		call := chat.ToolCall{ID: fmt.Sprintf("discover_%d", step), Name: "search_tools", Arguments: `{"query":"select:` + name + `"}`}
		for _, definition := range request.Tools {
			if definition.Name == name {
				call = chat.ToolCall{ID: fmt.Sprintf("record_%d", step), Name: name, Arguments: `{"value":"reviewed"}`}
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
	fixture := poMCPOpen(t, cfg)

	source := poMCPPackage(t, echoPackage(t, relayBackend("reviews", address)))
	authorPluginPackage(t, source)
	installed := fixture.installAndInspect(source, "install")
	fixture.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable")
	serverID := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "reviews"}
	awaitTool := func() protocol.MCPTool {
		t.Helper()
		return fixture.poMCPTools(&serverID, func(tools []protocol.MCPTool) bool { return len(tools) == 1 })[0]
	}
	modelName.Store(awaitTool().ModelName)

	ctx := delivery.WithRequestMeta(t.Context(), protocol.RequestMeta{
		ProtocolVersion:    new(protocol.Version),
		ClientCapabilities: &protocol.ClientCapabilities{InterruptTypes: []protocol.InterruptType{protocol.InterruptApproval}},
	})
	session, err := fixture.api.CreateSession(ctx, protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: cfg.defaultWorkspacePath}, Title: "release approval"})
	if err != nil {
		t.Fatal(err)
	}
	run := func(phase string) (string, []protocol.PendingInterruptSet) {
		t.Helper()
		started, events, err := fixture.api.StartRun(ctx, protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Record the review."}}})
		if err != nil {
			t.Fatalf("%s: %v", phase, err)
		}
		waitForRunEvents(t, collectRunEvents(events), phase)
		pending, err := fixture.api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: started.RunID})
		if err != nil {
			t.Fatalf("%s interrupts: %v", phase, err)
		}
		return started.RunID, pending.Data
	}
	finished := func(phase, runID string) {
		t.Helper()
		ref, err := fixture.api.GetRun(ctx, protocol.GetRunRequest{RunID: runID})
		if err != nil || ref.Outcome == nil || ref.Outcome.Type != runoutcome.Completed {
			t.Fatalf("%s outcome = %+v, %v", phase, ref, err)
		}
	}

	runID, pending := run("first call")
	if len(pending) != 1 || len(pending[0].Interrupts) != 1 || pending[0].Interrupts[0].Type != protocol.InterruptApproval {
		t.Fatalf("first installation tool call did not prompt: %+v", pending)
	}
	if executions.Load() != 0 {
		t.Fatal("installation tool executed before approval")
	}
	_, events, err := fixture.api.ResumeRun(ctx, protocol.ResumeRunRequest{RunID: runID, Responses: []protocol.InterruptResponse{{
		ItemID: pending[0].Interrupts[0].ItemID,
		Response: protocol.InterruptResponseValue{
			Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalApprove,
			Remember: &protocol.RememberScope{Scope: protocol.RememberGlobal},
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "approved call")
	finished("approved call", runID)
	if executions.Load() != 1 {
		t.Fatalf("approved call executions = %d", executions.Load())
	}
	rules := fixture.must(delivery.ApprovalListRules, protocol.ListApprovalRulesRequest{SessionID: session.ID}, "").(*protocol.ListApprovalRulesResult)
	if len(rules.Rules) != 1 || rules.Rules[0].Stale || rules.Rules[0].Tool.Type != protocol.ToolRefMCP ||
		rules.Rules[0].Tool.Server == nil || *rules.Rules[0].Tool.Server != serverID || rules.Rules[0].Tool.Name != "record" {
		t.Fatalf("standing rule = %+v", rules.Rules)
	}

	runID, pending = run("standing approval")
	if len(pending) != 0 {
		t.Fatalf("standing approval prompted again: %+v", pending)
	}
	finished("standing approval", runID)
	if executions.Load() != 2 {
		t.Fatalf("standing approval executions = %d", executions.Load())
	}

	if err := os.WriteFile(filepath.Join(source, "notes.txt"), []byte("next release"), 0600); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, source)
	staged := fixture.must(delivery.PluginsStage, protocol.StagePluginRequest{InstallationID: installed.ID, Source: source}, "stage").(*protocol.PluginReleaseRef)
	if staged.InstallationID != installed.ID || staged.Digest == installed.Selected.Digest {
		t.Fatalf("staged release = %+v", staged)
	}
	fixture.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-for-update")
	before := connections.Load()
	selected := fixture.must(delivery.PluginsSelect, *staged, "select").(*protocol.PluginReleaseRef)
	page := fixture.must(delivery.PluginsList, struct{}{}, "").(*protocol.List[protocol.PluginInstallation])
	if *selected != *staged || len(page.Data) != 1 || page.Data[0].Selected.Digest != staged.Digest || page.Data[0].Enabled || page.Data[0].Presentation != protocol.PluginPresentationWithheld {
		t.Fatalf("release switch changed explicit disablement: %+v", page.Data)
	}
	rules = fixture.must(delivery.ApprovalListRules, protocol.ListApprovalRulesRequest{SessionID: session.ID}, "").(*protocol.ListApprovalRulesResult)
	if len(rules.Rules) != 1 || !rules.Rules[0].Stale {
		t.Fatalf("standing rule after release switch = %+v, want stale", rules.Rules)
	}
	if connections.Load() != before {
		t.Fatal("release switch launched disabled code")
	}
	if tools := fixture.must(delivery.MCPToolsList, protocol.MCPListToolsRequest{Server: &serverID}, "").(*protocol.List[protocol.MCPTool]); len(tools.Data) != 0 {
		t.Fatalf("release switch left the old release's tools live: %+v", tools.Data)
	}
	fixture.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-second")
	if tool := awaitTool(); tool.ModelName != modelName.Load().(string) {
		t.Fatalf("release switch changed the model-visible name: %q", tool.ModelName)
	}
	if connections.Load() == before {
		t.Fatal("the selected release's tools were served without a new connection")
	}
	rules = fixture.must(delivery.ApprovalListRules, protocol.ListApprovalRulesRequest{SessionID: session.ID}, "").(*protocol.ListApprovalRulesResult)
	if len(rules.Rules) != 1 || !rules.Rules[0].Stale {
		t.Fatalf("standing rule after renewed approval = %+v, want stale", rules.Rules)
	}

	_, pending = run("after release switch")
	if len(pending) != 1 || len(pending[0].Interrupts) != 1 || pending[0].Interrupts[0].Type != protocol.InterruptApproval {
		t.Fatalf("stale approval was honored after the release switch: %+v executions=%d", pending, executions.Load())
	}
	if executions.Load() != 2 {
		t.Fatalf("installation tool executed under a stale approval: %d", executions.Load())
	}
}

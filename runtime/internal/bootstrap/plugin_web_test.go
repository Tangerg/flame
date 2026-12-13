package bootstrap

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	"github.com/Tangerg/scope/tools/web"
)

func TestWebInstalledSecretsBelongToInstallationAndModelReadsHaveDefiniteRefusals(t *testing.T) {
	t.Setenv("JINA_API_KEY", "parent-jina-fixture-key")
	t.Setenv("TAVILY_API_KEY", "parent-tavily-fixture-key")
	var name, failureText atomic.Value
	name.Store("")
	failureText.Store("")
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		target := name.Load().(string)
		for _, message := range request.Messages {
			for _, part := range message.Parts {
				if part.ToolResult != nil && part.ToolResult.Name == target {
					if !part.ToolResult.IsError || len(part.ToolResult.Output.Content) != 1 {
						t.Error("unconfigured read lost its refusal")
					} else {
						failureText.Store(part.ToolResult.Output.Content[0].Text)
					}
					return completedTextResponse("search is not configured"), nil
				}
			}
		}
		result := toolResultNamed(request, "search_tools")
		if result == nil {
			return toolCallResponse(loadToolsCall("discover-web", target, "web_fetch", target, "web_missing")), nil
		}
		if len(result.Output.Content) != 1 || !strings.Contains(result.Output.Content[0].Text, "web_missing") {
			t.Error("partial selection silently discarded the unavailable tool")
		}
		var search, fetch int
		for _, definition := range request.Tools {
			switch definition.Name {
			case target:
				search++
			case "web_fetch":
				fetch++
			case "web_read_page", "web_request":
				t.Errorf("selection loaded an unrequested tool %s", definition.Name)
			}
		}
		if search != 1 || fetch != 1 {
			t.Errorf("expected both selected tools once, got search=%d fetch=%d", search, fetch)
			return completedTextResponse("missing tools"), nil
		}
		return toolCallResponse(chat.ToolCall{ID: "search-web", Name: target, Arguments: `{"query":"fixture query","max_results":1}`}), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	cfg.approvalMode = approval.ModeYolo
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "web"))
	if len(installed.Selected.Inputs) != 3 {
		t.Fatal("web credential inputs are missing")
	}
	for _, input := range installed.Selected.Inputs {
		if (input.ID != "http-allowed-hosts" && !input.Secret) || input.Required {
			t.Fatal("web credentials do not use optional private inputs")
		}
	}
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "web"}
	tools := r.poMCPTools(server, func(tools []protocol.MCPTool) bool { return len(tools) == 4 })
	for _, tool := range tools {
		matches := 0
		for _, c := range installed.Selected.Components {
			if s := c.Selector; s != nil && s.Type == extension.RendererMCPTool && s.Server == server.Name && s.Name == tool.Name && !c.InlineResult && c.Placement == extension.ComponentPlacementToolResultRenderer {
				matches++
			}
		}
		if matches != 1 {
			t.Fatalf("installed Web tool %q has %d result readers", tool.Name, matches)
		}
		if tool.Name == "search" {
			if tool.Title == "" {
				t.Fatal("the installed search tool has no display title")
			}
			name.Store(tool.ModelName)
		}
	}
	if name.Load().(string) == "" {
		t.Fatal("installed search tool is missing")
	}
	contracts, err := plugincontract.ParseCapability([]byte(testsupport.WebCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	input, err := framevalue.EncodeJSON(web.SearchRequest{Query: "fixture query", MaxResults: 1})
	if err != nil {
		t.Fatal(err)
	}
	request := protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: installed.ID,
			Digest:         installed.Selected.Digest,
			Contribution:   "web-operations",
			Contract:       contracts.Identity().String(),
			Method:         testsupport.WebSearchV1Method,
			Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
		},
		Input: input.String(),
	}
	typed := r.must(delivery.PluginsCall, request, "").(*protocol.CallPluginResponse)
	if typed.Failure == nil || typed.Failure.Code != "search_not_configured" {
		t.Fatalf("parent credentials became installation authority: %+v", typed)
	}
	request.Route.Method, request.Input = testsupport.WebRequestV1Method, `{"url":"https://example.invalid/fixture"}`
	requireReplayablePluginRefusal(t, r, request, "http_unconfigured")
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Web search"}, "web-session").(*protocol.Session)
	started := r.Endpoint().Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Search for the fixture query."}}}, protocol.CallMetadata{IdempotencyKey: "web-run", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if started.Failure != nil {
		t.Fatal(started.Failure)
	}
	for _, err := range started.Events {
		if err != nil {
			t.Fatal(err)
		}
	}
	run := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: started.Value.(*protocol.StartRunResponse).RunID}, "").(*protocol.RunRef)
	if run.Outcome == nil || run.Outcome.Type != runoutcome.Completed || failureText.Load().(string) != typed.Failure.Message {
		t.Fatalf("installed refusal parity: %+v typed=%+v model=%s", run, typed.Failure, failureText.Load())
	}
	items := r.must(delivery.ItemsList, protocol.ListItemsRequest{Scope: protocol.ItemListScope{Type: protocol.ItemScopeRun, RunID: run.ID}}, "").(*protocol.ListItemsResponse)
	for _, item := range items.Data {
		if item.Tool != nil && item.Tool.Name == name.Load().(string) {
			if item.ApprovalDecision != "" || item.Error == nil || item.Error.Type != protocol.ProblemToolRejected || item.Error.Detail != typed.Failure.Message {
				t.Fatalf("installation refusal misattributed: decision=%q error=%+v", item.ApprovalDecision, item.Error)
			}
			return
		}
	}
	t.Fatal("missing installed Web Tool result")
}

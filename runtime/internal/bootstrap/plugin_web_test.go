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
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestWebInstalledSecretsBelongToInstallationAndModelReadsHaveDefiniteRefusals(t *testing.T) {
	t.Setenv("JINA_API_KEY", "parent-jina-fixture-key")
	t.Setenv("TAVILY_API_KEY", "parent-tavily-fixture-key")
	var name, failureText atomic.Value
	name.Store("")
	failureText.Store("")
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		target := name.Load().(string)
		if result := toolResultNamed(request, target); result != nil {
			if !result.IsError || len(result.Output.Content) != 1 {
				t.Error("unconfigured read lost its refusal")
			} else {
				failureText.Store(result.Output.Content[0].Text)
			}
			return completedTextResponse("search is not configured"), nil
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
	makeRequest := installedCapabilityRequests(t, installed, "web-operations", testsupport.WebCapabilityJSON)
	for _, request := range []protocol.CallPluginRequest{
		makeRequest(testsupport.WebSearchV1Method, testsupport.WebSearchV1Input{Query: "   "}),
		makeRequest(testsupport.WebFetchV1Method, testsupport.WebFetchV1Input{Url: "abc"}),
		makeRequest(testsupport.WebBrowseV1Method, testsupport.WebBrowseV1Input{SnapshotId: "private", Offset: generatedNumber(t, "0")}),
		makeRequest(testsupport.WebSearchV1Method, testsupport.WebSearchV1Input{Query: "fixture query", MaxResults: generatedNumber(t, "1")}),
	} {
		r.mustFail(delivery.PluginsCall, request, "", protocol.ErrAudienceForbidden)
	}
	httpRequest := makeRequest(testsupport.WebRequestV1Method, testsupport.WebRequestV1Input{Url: "https://example.invalid/fixture"})
	const key = "web-request-without-host"
	r.mustFail(delivery.PluginsCall, httpRequest, key, protocol.ErrAudienceForbidden)
	lookup := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: key}, "").(*protocol.CommandLookup)
	if lookup.State != "absent" {
		t.Fatalf("unauthorized HTTP request was admitted: %+v", lookup)
	}
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Web search"}, "web-session").(*protocol.SessionInfo)
	runID := r.runText(session.ID, "Search for the fixture query.", "web-run")
	run := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
	const missingCredential = "web: Tavily credentials are not configured"
	if run.Outcome == nil || run.Outcome.Kind != runoutcome.Completed || failureText.Load().(string) != missingCredential {
		t.Fatalf("the model must see an unconfigured installation despite parent credentials: %+v model=%s", run, failureText.Load())
	}
	items := r.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: run.Key(), RunID: run.ID, Order: protocol.ItemOrderAsc}, "").(*protocol.Page[protocol.Item])
	for _, item := range items.Data {
		if item.Body.Tool != nil && "web_"+item.Body.Tool.Name == name.Load().(string) {
			if len(item.Body.Decisions) != 0 || item.Body.Problem == nil || item.Body.Problem.Code != protocol.ProblemToolRejected || item.Body.Problem.Message != failureText.Load().(string) {
				t.Fatalf("installation refusal misattributed: decisions=%+v error=%+v", item.Body.Decisions, item.Body.Problem)
			}
			return
		}
	}
	t.Fatal("missing installed Web Tool result")
}

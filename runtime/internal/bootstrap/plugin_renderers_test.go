package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestInstalledRenderersPublishToolAndFileSelectors(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	installed := r.installAndInspect(filepath.Join(firstPartyPackages, "tool-results"), fixtureCommandKey("install-tools"))
	var component protocol.PluginClientComponent
	shaped := false
	for _, value := range installed.Details.Components {
		if value.InlineResult {
			t.Fatalf("supporting tool result %q declared inline", value.ID)
		}
		if value.Selector != nil && value.Selector.Kind == extension.RendererResultShape {
			if value.Selector.Name != "" || !value.Selector.Shape.Valid() {
				t.Fatalf("published result selector: %+v", value.Selector)
			}
			shaped = true
		}
		if value.ID == "shell" {
			component = value
		}
	}
	if !shaped {
		t.Fatal("installed package has no structural result selector")
	}
	if component.Selector == nil || component.Selector.Kind != extension.RendererBuiltInTool || component.Selector.Name != "shell" || component.Scope != extension.ComponentScopeToolResult || component.Placement != extension.ComponentPlacementToolResultRenderer {
		t.Fatalf("selector: %+v", component)
	}
	files := r.installAndInspect(filepath.Join(firstPartyPackages, "file-renderers"), fixtureCommandKey("install-files"))
	if len(files.Details.Diagnostics) != 0 || len(files.Details.Components) != 3 || len(installed.Details.Diagnostics) != 0 {
		t.Fatalf("renderer admission: tools=%v files=%v", installed.Details.Diagnostics, files.Details.Diagnostics)
	}
	for _, entry := range files.Details.Components {
		if entry.Scope != extension.ComponentScopeFile || entry.Placement != extension.ComponentPlacementFileRenderer || entry.Selector == nil || entry.Selector.Kind != extension.RendererFileExtension {
			t.Fatalf("file selector: %+v", entry)
		}
	}
}

func TestAssistantBlockKeepsItsSourceAndActionAcrossRestart(t *testing.T) {
	answer := func(id string) string {
		return "## Delivery review\n\n```a2ui render\nroot = Button(label, _, Event(\"" + id + "\", {id: \"example-review\", expectedRevision: 1, status: \"resolved\"}))\nlabel = Text(\"Resolve review\")\n```\n\nConfirm the review before resolving it."
	}
	const operations = "genui_operations"
	model, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (_ *chat.Response, err error) {
		defer func() {
			if err != nil {
				t.Errorf("model request: %.700s", err)
			}
		}()
		if len(request.Tools) == 0 {
			return completedTextResponse("Delivery review"), nil
		}
		skill := toolResultNamed(request, "load_skill")
		if skill == nil {
			directory, err := deferredCatalogOf(request)
			if err != nil {
				return nil, err
			}
			if !strings.Contains(directory, "flame-genui") || !strings.Contains(directory, "A2UI Express") || strings.Contains(directory, "DataTable(") || strings.Contains(directory, "Plot(") {
				return nil, fmt.Errorf("expected only the skill summary in the initial directory: %s", directory)
			}
			if !hasToolDefinition(request.Tools, "load_skill") {
				return nil, errors.New("load_skill is missing from the initial request")
			}
			return toolCallResponse(chat.ToolCall{ID: "instructions", Name: "load_skill", Arguments: `{"name":"flame-genui"}`}), nil
		}
		body, _ := skill.Output.Text()
		if skill.IsError || !strings.Contains(body, "a2ui render") || strings.Contains(body, "DataTable(") || strings.Contains(body, "Plot(") {
			return nil, fmt.Errorf("missing Express instructions or catalog: %s", body)
		}
		pages := []struct {
			task     string
			required []string
		}{
			{"explore", []string{"DataTable(", "lookup(", "groupBy("}},
			{"compare", []string{"Plot(", "derive(", "aggregate("}},
			{"plot", []string{"Plot(", "Sparkline(", "sequence("}},
			{"explain", []string{"Diagram(", "playback", "sinDeg(", "handle"}},
			{"review", []string{"Diff(", "Image("}},
			{"actions", []string{operations, "OperationResult(", "followup"}},
		}
		loaded := make(map[string]string)
		for _, result := range clonedToolResults(request.Messages) {
			if result.Name != "read_skill_resource" {
				continue
			}
			text, _ := result.Output.Text()
			if result.IsError {
				return nil, fmt.Errorf("read GenUI resource: %s", text)
			}
			loaded[result.ID] = text
		}
		for _, page := range pages {
			path := "references/" + page.task + ".md"
			if !strings.Contains(body, path) {
				return nil, fmt.Errorf("missing GenUI task %s", path)
			}
			text, ok := loaded[page.task]
			if !ok {
				if !hasToolDefinition(request.Tools, "read_skill_resource") {
					return nil, errors.New("skill references require an extra tool discovery call")
				}
				call := chat.ToolCall{ID: page.task, Name: "read_skill_resource", Arguments: fmt.Sprintf(`{"name":"flame-genui","path":"%s"}`, path)}
				return toolCallResponse(call), nil
			}
			for _, required := range page.required {
				if !strings.Contains(text, required) {
					return nil, fmt.Errorf("GenUI task %s missing %s", path, required)
				}
			}
		}
		var installation string
		for _, result := range clonedToolResults(request.Messages) {
			if result.Name != operations {
				continue
			}
			text, _ := result.Output.Text()
			var page struct {
				Action  string `json:"action"`
				Method  string `json:"method_json"`
				Entries []struct {
					Installation string `json:"installation_id"`
					Method       string `json:"method"`
				} `json:"entries"`
			}
			if result.IsError || json.Unmarshal([]byte(text), &page) != nil {
				return nil, fmt.Errorf("operation discovery: %s", text)
			}
			if page.Action != "" {
				var signature struct {
					Operation map[string]any `json:"operation"`
					Input     map[string]any `json:"input"`
					Output    map[string]any `json:"output"`
				}
				if err := json.Unmarshal([]byte(page.Method), &signature); err != nil || signature.Operation["name"] != reviewUpdateMethod || signature.Input == nil || signature.Output == nil {
					return nil, fmt.Errorf("missing schemas for the review button: %s", page.Method)
				}
				if signature.Operation["callable"] != nil || signature.Operation["budget"] != nil {
					return nil, fmt.Errorf("button inherited the backend's authority: %v", signature.Operation)
				}
				return completedTextResponse(answer(page.Action)), nil
			}
			if len(page.Entries) != 1 || page.Entries[0].Method != reviewUpdateMethod {
				return nil, fmt.Errorf("expected only the requested review action: %s", text)
			}
			installation = page.Entries[0].Installation
		}
		if installation == "" {
			return toolCallResponse(deferredToolCall(request, "find-actions", chat.ToolCall{ID: "list-actions", Name: operations, Arguments: `{"query":"REVIEWS.update"}`})), nil
		}
		args := fmt.Sprintf(`{"installation_id":%q,"contribution":"review-operations","method":%q}`, installation, reviewUpdateMethod)
		return toolCallResponse(chat.ToolCall{ID: "bind-action", Name: operations, Arguments: args}), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = testChatResolver(model)
	r := poMCPOpen(t, cfg)
	skills := poMCPActivate(r, filepath.Join(firstPartyPackages, "skills"))
	waitCallContributorState(t, r, skills.ID, protocol.MCPServerReady)
	reviews := r.installAndInspect(reviewExamplePackage(t), fixtureCommandKey("install-reviews"))
	r.must(delivery.PluginsSetEnablement, r.enablement(reviews.ID, true), fixtureCommandKey("enable-reviews"))
	reviewServer := installedServerKey(reviews.ID, "reviews")
	r.poMCPTools(&reviewServer, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	installed := r.installAndInspect(filepath.Join(firstPartyPackages, "genui"), fixtureCommandKey("install-genui"))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("enable-genui"))
	server := installedServerKey(installed.ID, "genui")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 })
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Delivery review"}}, fixtureCommandKey("review")).(*protocol.SessionInfo)
	observed, events, err := r.api.startObserved(t.Context(), session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Check the supported analysis, chart, diagram and comparison options and show a button for resolving this review."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	view := awaitBoundary(t, events, "the assistant answer")
	if root := view.Info.Current.Latest; root == nil || root.Outcome == nil || root.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("assistant answer did not complete: current=%+v requests=%+v", view.Info.Current, view.Requests.Data)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	release := r.pluginInstallation(installed.ID).Details
	if len(release.Diagnostics) != 0 || len(release.Components) != 1 {
		t.Fatalf("GenUI admission: %+v", release)
	}
	component := release.Components[0]
	if component.Selector == nil || component.Selector.Kind != extension.RendererMarkdownFence || component.Selector.Name != "a2ui" ||
		component.Scope != extension.ComponentScopeSession || component.Placement != extension.ComponentPlacementAssistantBlockRenderer {
		t.Fatalf("GenUI block: %+v", component)
	}
	items := r.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: observed.SessionKey, RunID: observed.RunID, Order: protocol.ItemOrderAsc}, "").(*protocol.Page[protocol.Item])
	var details struct {
		Operation struct {
			ID      string                    `json:"id"`
			Binding protocol.InvocationTarget `json:"binding"`
			Kind    string                    `json:"kind"`
		} `json:"operation"`
	}
	var restored string
	for _, item := range items.Data {
		if source := item.Body.Tool; source != nil && source.Name == "operations" && len(item.Body.Structured) > 0 {
			if source.Origin != protocol.ToolMCP || source.ServerID != server || source.Fingerprint == "" || item.State != protocol.ItemSettled {
				t.Fatalf("restored operation lost its producer: %+v", source)
			}
			if err := json.Unmarshal(item.Body.Structured, &details); err != nil {
				t.Fatal(err)
			}
		}
		if item.Kind == protocol.ItemAssistant && item.State == protocol.ItemSettled {
			for _, block := range item.Body.Blocks {
				if block.Kind == protocol.BlockText {
					restored = block.Text
				}
			}
		}
	}
	op := details.Operation
	if op.ID == "" || op.Kind != "command" || op.Binding != reviewRequest(t, reviews, reviewUpdateMethod, resolveReview).InvocationTarget || restored != answer(op.ID) {
		t.Fatalf("restored action %+v and answer %q", op, restored)
	}
	if got := readReview(r, reviews); got.Revision != 1 {
		t.Fatalf("display invoked the review command: %+v", got)
	}
}

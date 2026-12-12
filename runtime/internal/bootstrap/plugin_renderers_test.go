package bootstrap

import (
	"context"
	"encoding/base64"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestToolComponentUsesSelectedImmutableBytes(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	source, err := filepath.Abs(filepath.Join(firstPartyPackages, "tool-results"))
	if err != nil {
		t.Fatal(err)
	}
	installed := r.installAndInspect(source, "install-tool-component")
	if len(installed.Selected.Diagnostics) != 0 {
		t.Fatalf("admission: %+v", installed.Selected)
	}
	var component protocol.PluginClientComponent
	shaped := false
	for _, value := range installed.Selected.Components {
		if value.InlineResult {
			t.Fatalf("supporting tool result %q declared inline", value.ID)
		}
		if value.Selector != nil && value.Selector.Type == extension.RendererResultShape {
			if value.Selector.Name != "" || !value.Selector.Shape.Valid() {
				t.Fatalf("published result selector: %+v", value.Selector)
			}
			if err := protocol.ValidateWireTree(value); err != nil {
				t.Fatalf("published result component: %v", err)
			}
			shaped = true
		}
		if value.ID == "grep" {
			component = value
		}
	}
	if !shaped {
		t.Fatal("installed package has no structural result selector")
	}
	if component.Selector == nil || component.Selector.Type != extension.RendererBuiltInTool || component.Selector.Name != "grep" || component.Scope != extension.ComponentScopeToolResult || component.Placement != extension.ComponentPlacementToolResultRenderer {
		t.Fatalf("selector: %+v", component)
	}
	request := protocol.ReadPluginResourceRequest{PluginReleaseRef: protocol.PluginReleaseRef{InstallationID: installed.ID, Digest: installed.Selected.Digest}, ComponentID: component.ID, Path: component.Entry}
	refused := func(input protocol.ReadPluginResourceRequest, want error) {
		t.Helper()
		result := r.Endpoint().Invoke(t.Context(), delivery.PluginsReadResource, input, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
		if !errors.Is(result.Failure, want) {
			t.Fatalf("read: %v, want %v", result.Failure, want)
		}
	}
	refused(request, protocol.ErrPluginDisabled)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-tool-component")
	resource := r.must(delivery.PluginsReadResource, request, "").(*protocol.PluginResource)
	body, err := base64.StdEncoding.DecodeString(resource.Body)
	if err != nil {
		t.Fatal(err)
	}
	authored, err := os.ReadFile(filepath.Join(source, component.Entry))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != string(authored) {
		t.Fatal("component differs from admitted bytes")
	}
	wrong := request
	wrong.ComponentID = "unknown"
	refused(wrong, protocol.ErrPluginNotFound)
	wrong = request
	wrong.Digest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	refused(wrong, protocol.ErrPluginStale)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-tool-component")
	refused(request, protocol.ErrPluginDisabled)
}

func TestInlineToolResultPresentationSurvivesRestart(t *testing.T) {
	const presentation = `{"title":"Summary","messages":[{"version":"1.0","createSurface":{
		"surfaceId":"summary","catalogId":"https://flame.app/a2ui/catalog/v1","sendDataModel":false,
		"dataModel":{"data":{},"draft":{}},"components":[
			{"id":"root","component":"Evidence","title":"Build log","location":"Build 42, line 8","excerpt":"All checks passed","child":"note"},
			{"id":"note","component":"Text","text":"Verified locally"}
		]
	}}]}`
	model, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 || toolResultNamed(request, "genui_present") != nil {
			return completedTextResponse("Summary"), nil
		}
		catalog := toolResultNamed(request, "genui_catalog")
		if catalog == nil {
			return toolCallResponse(deferredToolCall(request, "find-catalog", chat.ToolCall{ID: "catalog", Name: "genui_catalog", Arguments: `{}`})), nil
		}
		if catalog.IsError {
			return nil, errors.New("GenUI could not supply its default catalog")
		}
		return toolCallResponse(deferredToolCall(request, "find-present", chat.ToolCall{ID: "present", Name: "genui_present", Arguments: presentation})), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = testChatResolver(model)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "genui"))
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "genui"}
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 2 })

	assertPresentation := func(release protocol.PluginRelease) {
		t.Helper()
		if len(release.Diagnostics) != 0 || len(release.Components) != 1 {
			t.Fatalf("GenUI admission: %+v", release)
		}
		component := release.Components[0]
		if !component.InlineResult || component.Selector == nil ||
			component.Selector.Type != extension.RendererMCPTool || component.Selector.Server != "genui" || component.Selector.Name != "present" ||
			component.Scope != extension.ComponentScopeToolResult || component.Placement != extension.ComponentPlacementToolResultRenderer {
			t.Fatalf("GenUI presentation: %+v", component)
		}
	}
	assertPresentation(installed.Selected)

	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Summary"}, "summary").(*protocol.Session)
	run, events, err := r.api.StartRun(protocolLifecycleContext(t.Context()), protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Show a summary without any actions."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "the inline summary")
	r = reopenPluginRuntime(t, r, &cfg)
	items := r.must(delivery.ItemsList, protocol.ListItemsRequest{Scope: protocol.ItemListScope{Type: protocol.ItemScopeRun, RunID: run.RunID}}, "").(*protocol.ListItemsResponse)
	var result struct {
		Title      string `json:"title"`
		Messages   []any  `json:"messages"`
		Operations []any  `json:"operations"`
	}
	for _, item := range items.Data {
		if item.Tool != nil && item.Tool.Name == "genui_present" {
			source := item.Tool.Source
			if source == nil || source.Ref.Type != protocol.ToolRefMCP || source.Ref.Server == nil ||
				source.Ref.Server.Origin.InstallationID != installed.ID || source.Ref.Server.Name != "genui" || source.Ref.Name != "present" {
				t.Fatalf("restored presentation lost its producer: %+v", source)
			}
			if err := json.Unmarshal(item.Tool.Result, &result); err != nil {
				t.Fatal(err)
			}
		}
	}
	if result.Title != "Summary" || len(result.Messages) != 1 || result.Operations == nil || len(result.Operations) != 0 {
		t.Fatalf("restored interface without actions: %+v", result)
	}
	restored := r.must(delivery.PluginsList, struct{}{}, "").(*protocol.List[protocol.PluginInstallation])
	for _, candidate := range restored.Data {
		if candidate.ID == installed.ID {
			assertPresentation(candidate.Selected)
			return
		}
	}
	t.Fatalf("GenUI installation %q missing after restart", installed.ID)
}

func TestFileComponentUsesSelectedImmutableBytes(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	source, err := filepath.Abs(filepath.Join(firstPartyPackages, "file-renderers"))
	if err != nil {
		t.Fatal(err)
	}
	installed := r.installAndInspect(source, "install-file-component")
	if len(installed.Selected.Diagnostics) != 0 || len(installed.Selected.Components) != 3 {
		t.Fatalf("file component admission: %+v", installed.Selected)
	}
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-file-component")
	for _, component := range installed.Selected.Components {
		if component.Scope != extension.ComponentScopeFile || component.Placement != extension.ComponentPlacementFileRenderer || component.Selector == nil || component.Selector.Type != extension.RendererFileExtension {
			t.Fatalf("file selector: %+v", component)
		}
		request := protocol.ReadPluginResourceRequest{PluginReleaseRef: protocol.PluginReleaseRef{InstallationID: installed.ID, Digest: installed.Selected.Digest}, ComponentID: component.ID, Path: component.Entry}
		resource := r.must(delivery.PluginsReadResource, request, "").(*protocol.PluginResource)
		body, err := base64.StdEncoding.DecodeString(resource.Body)
		if err != nil {
			t.Fatal(err)
		}
		authored, err := os.ReadFile(filepath.Join(source, component.Entry))
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != string(authored) {
			t.Fatal("file component differs from admitted resource")
		}
	}
}

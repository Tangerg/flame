package bootstrap

import (
	"context"
	"encoding/json/jsontext"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

func TestDiscoveryAndTranscriptUseTheDeclaredToolTitle(t *testing.T) {
	const (
		modelTool = "notes_create"
		title     = "Create a journal entry"
	)
	remote := sdk.NewServer(&sdk.Implementation{Name: "notes"}, nil)
	create := func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "created"}}}, nil
	}
	remote.AddTool(&sdk.Tool{Name: "create", Title: title, InputSchema: jsontext.Value(`{"type":"object"}`)}, create)
	remote.AddTool(&sdk.Tool{
		Name:        "profile",
		Title:       "Create a directory entry for a journalist",
		Description: "Add a writer to the directory.\n\nUse notes_create for a journal entry.",
		InputSchema: jsontext.Value(`{"type":"object"}`),
	}, create)
	transport := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return remote }, nil))
	t.Cleanup(transport.Close)
	model, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("title"), nil
		}
		if toolResultNamed(request, modelTool) != nil {
			return completedTextResponse("created"), nil
		}
		if slices.ContainsFunc(request.Tools, func(tool toolcontract.Definition) bool { return tool.Name == "notes_profile" }) {
			t.Error("a search requiring journal loaded the journalist directory tool")
		}
		if slices.ContainsFunc(request.Tools, func(tool toolcontract.Definition) bool { return tool.Name == modelTool }) {
			return toolCallResponse(chat.ToolCall{ID: "create-note", Name: modelTool, Arguments: `{}`}), nil
		}
		if result := toolResultNamed(request, string(builtin.SearchTools)); result != nil {
			t.Errorf("search by title did not make %s callable: %+v", modelTool, result.Output)
			return completedTextResponse("missing tool"), nil
		}
		return toolCallResponse(chat.ToolCall{
			ID: "discover-note", Name: string(builtin.SearchTools), Arguments: `{"query":"+journal entry","limit":2}`,
		}), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(model)
	cfg.approvalMode = approval.ModeYolo
	runtime := poMCPOpen(t, cfg)
	installExternalConnector(runtime)
	server := runtime.createUserServer(protocol.MCPServerDraft{
		Name: "notes", Enabled: true, HandshakeMS: 5000,
		Connection: protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: transport.URL},
	}, fixtureCommandKey("register-notes"))
	tools := runtime.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 2 })
	if !slices.ContainsFunc(tools, func(tool protocol.MCPTool) bool { return tool.Title == title && tool.ModelName == modelTool }) {
		t.Fatalf("advertised tool lost its title or call name: %+v", tools)
	}
	ctx := t.Context()
	session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "titled tool"}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Create a journal entry."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "the titled Tool call")
	finished, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run = %+v, %v", finished, err)
	}
	items := runtime.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: started.SessionKey, RunID: started.RunID, Order: protocol.ItemOrderAsc}, "").(*protocol.Page[protocol.Item])
	for _, item := range items.Data {
		if item.Body.Tool != nil && item.Body.Tool.Name == "create" {
			if item.Body.Title != title {
				t.Fatalf("recorded Tool title = %q, want %q", item.Body.Title, title)
			}
			return
		}
	}
	t.Fatalf("no %s call in the transcript: %+v", modelTool, items.Data)
}

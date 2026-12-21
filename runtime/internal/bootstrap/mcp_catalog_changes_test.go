package bootstrap

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	toolcontract "github.com/Tangerg/scope/core/tool"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestMCPNotificationUpdatesManagementAndSubsequentRunDiscovery(t *testing.T) {
	remote := sdk.NewServer(&sdk.Implementation{Name: "catalog"}, nil)
	result := func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		return &sdk.CallToolResult{}, nil
	}
	remote.AddTool(&sdk.Tool{Name: "read", InputSchema: jsontext.Value(`{"type":"object"}`)}, result)
	transport := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return remote }, nil))
	t.Cleanup(transport.Close)
	var target atomic.Value
	target.Store("catalog_read")
	var seen sync.Map
	var mu sync.Mutex
	attempts := make(map[string]int)
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("title"), nil
		}
		name := target.Load().(string)
		if name == "catalog_write" && slices.ContainsFunc(request.Tools, func(definition toolcontract.Definition) bool { return definition.Name == "catalog_read" }) {
			return nil, fmt.Errorf("removed tool was advertised to the next Run")
		}
		if slices.ContainsFunc(request.Tools, func(definition toolcontract.Definition) bool { return definition.Name == name }) {
			seen.Store(name, true)
			return completedTextResponse("discovered " + name), nil
		}
		mu.Lock()
		attempts[name]++
		count := attempts[name]
		mu.Unlock()
		if count > 3 {
			return nil, fmt.Errorf("target %q was not discovered", name)
		}
		call := loadToolsCall(fmt.Sprintf("discover-%d", count), name)
		message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	runtime := poMCPOpen(t, cfg)
	installExternalConnector(runtime)
	serverID := runtime.createUserServer(protocol.MCPServerDraft{
		Name: "catalog", Enabled: true, HandshakeMS: 5000,
		Connection: protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: transport.URL},
	}, fixtureCommandKey("create-catalog"))
	ready := func(name string) {
		t.Helper()
		runtime.poMCPTools(&serverID, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == name })
	}
	ready("read")
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "changing tools"}}, fixtureCommandKey("create-session")).(*protocol.SessionInfo)
	ctx := t.Context()
	execute := func(expected string) {
		t.Helper()
		started, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Discover " + expected}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitBoundary(t, events, expected)
		finished, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, runtime.api, started.RunID))
		if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("discovery Run = %+v, %v", finished, err)
		}
		if _, found := seen.Load(expected); !found {
			t.Fatalf("new Run never received %q from the current manifest", expected)
		}
	}
	execute("catalog_read")
	remote.RemoveTools("read")
	remote.AddTool(&sdk.Tool{Name: "write", InputSchema: jsontext.Value(`{"type":"object"}`)}, result)
	ready("write")
	target.Store("catalog_write")
	execute("catalog_write")
}

func TestLiveMCPCallKeepsItsOriginalContractAcrossCatalogChanges(t *testing.T) {
	const (
		sourceName          = "catalog"
		remoteTool          = "read"
		modelTool           = sourceName + "_" + remoteTool
		originalDescription = "Read the original value."
	)
	for _, scenario := range []struct {
		name        string
		updatedTool string
		description string
		wantCalls   int32
	}{
		{name: "sibling_added", updatedTool: "lookup", description: "Look up a value.", wantCalls: 1},
		{name: "original_contract_changed", updatedTool: remoteTool, description: "Read a different value.", wantCalls: 0},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var calls atomic.Int32
			remote := sdk.NewServer(&sdk.Implementation{Name: sourceName}, nil)
			publishTool := func(name, description string) {
				remote.AddTool(&sdk.Tool{Name: name, Description: description, InputSchema: jsontext.Value(`{"type":"object"}`)},
					func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
						calls.Add(1)
						return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "observed"}}}, nil
					})
			}
			publishTool(remoteTool, originalDescription)
			transport := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return remote }, nil))
			t.Cleanup(transport.Close)

			discovered := make(chan struct{})
			confirmDiscovery := sync.OnceFunc(func() { close(discovered) })
			resumeModel := make(chan struct{})
			releaseModel := sync.OnceFunc(func() { close(resumeModel) })
			defer releaseModel()
			model, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
				if len(request.Tools) == 0 {
					return completedTextResponse("title"), nil
				}
				if result := toolResultNamed(request, modelTool); result != nil {
					if result.IsError != (scenario.wantCalls == 0) {
						return nil, fmt.Errorf("captured Tool call returned %+v", result)
					}
					return completedTextResponse("The captured call was settled."), nil
				}
				for _, tool := range request.Tools {
					if tool.Name != modelTool {
						continue
					}
					if !strings.Contains(tool.Description, originalDescription) {
						return nil, fmt.Errorf("Run saw a replacement definition: %s", tool.Description)
					}
					confirmDiscovery()
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-resumeModel:
						return toolCallResponse(chat.ToolCall{ID: "invoke-captured", Name: modelTool, Arguments: `{}`}), nil
					}
				}
				return toolCallResponse(loadToolsCall("discover-captured", modelTool)), nil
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
				Name: sourceName, Enabled: true, HandshakeMS: 5000,
				Connection: protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: transport.URL},
			}, fixtureCommandKey("register-live-catalog"))
			runtime.poMCPTools(&server, func(tools []protocol.MCPTool) bool {
				return len(tools) == 1 && tools[0].Name == remoteTool
			})
			ctx := t.Context()
			session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Dispatch the original tool contract"}})
			if err != nil {
				t.Fatal(err)
			}
			started, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Read the original value."}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			completed := events
			waitForSignal(t, discovered, "the live Run to discover its original tool")
			publishTool(scenario.updatedTool, scenario.description)
			runtime.poMCPTools(&server, func(tools []protocol.MCPTool) bool {
				return slices.ContainsFunc(tools, func(tool protocol.MCPTool) bool {
					return tool.Name == scenario.updatedTool && tool.Description == scenario.description
				})
			})
			releaseModel()
			awaitBoundary(t, completed, "the captured Tool call to settle")
			finished, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
			if calls.Load() != scenario.wantCalls || err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
				t.Fatalf("Run = %+v, %v; actual MCP calls = %d, want %d", finished, err, calls.Load(), scenario.wantCalls)
			}
		})
	}
}

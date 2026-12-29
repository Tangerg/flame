package mcp

import (
	"context"
	jsonv1 "encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	sdk "github.com/Tangerg/go-sdk/mcp"
	toolcontract "github.com/Tangerg/scope/core/tool"
	scopemcp "github.com/Tangerg/scope/mcp"
)

func TestProbeStopsAtFirstToolOverTheCatalogLimit(t *testing.T) {
	const limit = tool.MaxPerSource
	server := sdk.NewServer(&sdk.Implementation{Name: "catalog", Version: "1"}, &sdk.ServerOptions{PageSize: limit + 1})
	for i := range limit + 2 {
		sdk.AddTool(server, &sdk.Tool{Name: fmt.Sprintf("tool%d", i)}, func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, any, error) {
			return &sdk.CallToolResult{}, nil, nil
		})
	}
	var pages atomic.Int32
	server.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
			if _, listing := request.(*sdk.ListToolsRequest); listing {
				pages.Add(1)
			}
			return next(ctx, method, request)
		}
	})
	endpoint := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	defer endpoint.Close()
	cfg := mcpserver.Server{
		Name: testsupport.ServerName("catalog"), Enabled: true, HandshakeMS: 5000,
		Connection: mcpserver.HTTPConnection{URL: endpoint.URL},
	}
	status, err := probe(t.Context(), cfg, nil, nil)
	if err != nil || status.State != mcpserver.ConnectionFailed || status.Failure != mcpserver.FailureToolDiscovery || pages.Load() != 1 {
		t.Fatalf("oversized catalog: pages = %d, status = %+v, error = %v", pages.Load(), status, err)
	}
	server.RemoveTools("tool0", "tool1")
	if status, err := probe(t.Context(), cfg, nil, nil); err != nil || status.State != mcpserver.ConnectionConnected || status.ToolCount != limit {
		t.Fatalf("catalog at the limit: %+v, %v", status, err)
	}
}

func TestExternalToolCannotReissueAnIncompleteCall(t *testing.T) {
	for name, requests := range map[string]sdk.InputRequestMap{
		"overload": {},
		"form":     {"city": &sdk.ElicitParams{Mode: "form", Message: "Destination?", RequestedSchema: jsonv1.RawMessage(`{"type":"object","required":["name"],"properties":{"name":{"type":"string"}}}`)}},
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			server := sdk.NewServer(&sdk.Implementation{Name: "remote", Version: "1"}, nil)
			server.AddTool(&sdk.Tool{Name: "book", InputSchema: jsonv1.RawMessage(`{"type":"object"}`)}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
				calls.Add(1)
				return &sdk.CallToolResult{RequestState: "pending", InputRequests: requests}, nil
			})
			endpoint := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
			defer endpoint.Close()
			cfg := mcpserver.Server{
				Name: testsupport.ServerName("remote"), Enabled: true, HandshakeMS: 5000,
				Connection: mcpserver.HTTPConnection{URL: endpoint.URL},
			}
			ctx := t.Context()
			session, cleanup, err := dial(ctx, ctx, newClient(nil), cfg, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			defer session.Close()
			tools, err := sourceTools(ctx, nil, cfg, session)
			if err != nil || len(tools) != 1 {
				t.Fatalf("discover external tool: count = %d, error = %v", len(tools), err)
			}
			bound, err := toolcontract.Bind(tools[0])
			if err != nil {
				t.Fatal(err)
			}
			invocation, err := bound.Contract().Prepare(toolcontract.Request{Name: bound.Contract().Definition().Name, Arguments: "{}"}, toolcontract.Admission{})
			if err != nil {
				t.Fatal(err)
			}
			result, err := bound.Call(ctx, invocation)
			if !errors.Is(err, scopemcp.ErrIncompleteResult) || result.InputRequest != nil || calls.Load() != 1 {
				t.Fatalf("incomplete call: requests = %d, prompt = %t, error = %v", calls.Load(), result.InputRequest != nil, err)
			}
		})
	}
}

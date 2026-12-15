package mcp

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func TestProbeStopsAtFirstToolOverTheCatalogLimit(t *testing.T) {
	const limit = mcpserver.MaxRemoteToolsPerServer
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
		Source: mcpserver.UserSource(), Name: testsupport.ServerName("catalog"), Enabled: true,
		Connection: mcpserver.HTTPConnection{URL: endpoint.URL},
	}
	err := probe(t.Context(), cfg, nil)
	if err == nil || pages.Load() != 1 {
		t.Fatalf("oversized catalog: pages = %d, error = %v", pages.Load(), err)
	}
	server.RemoveTools("tool0", "tool1")
	if err := probe(t.Context(), cfg, nil); err != nil {
		t.Fatalf("catalog at the limit: %v", err)
	}
}

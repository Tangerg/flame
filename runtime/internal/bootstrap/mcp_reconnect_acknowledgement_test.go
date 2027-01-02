package bootstrap

import (
	"context"
	"encoding/json/jsontext"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func TestMCPReconnectRequiresACommittedReceipt(t *testing.T) {
	const toolName = "record"
	remote := sdk.NewServer(&sdk.Implementation{Name: "reconnect-fixture"}, nil)
	remote.AddTool(&sdk.Tool{Name: toolName, InputSchema: jsontext.Value(`{"type":"object"}`)}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		return &sdk.CallToolResult{}, nil
	})
	mcpHTTP := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return remote }, nil)
	type transportGate struct {
		arrived chan struct{}
		release chan struct{}
	}
	var blocked atomic.Pointer[transportGate]
	blockTransport := func() (*transportGate, func()) {
		gate := &transportGate{arrived: make(chan struct{}, 1), release: make(chan struct{})}
		blocked.Store(gate)
		return gate, sync.OnceFunc(func() { close(gate.release) })
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if gate := blocked.Load(); gate != nil && req.Method == http.MethodPost {
			select {
			case gate.arrived <- struct{}{}:
			default:
			}
			select {
			case <-req.Context().Done():
				return
			case <-gate.release:
			}
		}
		mcpHTTP.ServeHTTP(w, req)
	}))
	t.Cleanup(upstream.Close)

	cfg := testRuntimeConfig(t)
	host := poMCPOpen(t, cfg)
	installExternalConnector(host)
	serverName := host.createUserServer(protocol.MCPServerDraft{
		Name: "reconnect-receipt", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: upstream.URL},
		HandshakeMS: 5000,
	}, "create-reconnect-server")
	ready := onlyTool(toolName)
	host.awaitTools(serverName, ready)
	requireVisible := func(phase string) {
		t.Helper()
		if tools := host.toolsFrom(serverName); !ready(tools) {
			t.Fatalf("%s tools = %+v, want the current connection", phase, tools)
		}
	}

	gate, release := blockTransport()
	defer release()
	request := host.serverTarget(serverName)
	const key = "reconnect-original-server"
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	refused := host.Endpoint().Invoke(t.Context(), delivery.MCPServersReconnect, request, protocol.CommandOptions{IdempotencyKey: key})
	allowReceipt()
	if refused.Failure == nil {
		t.Fatal("accepted reconnect despite a refused receipt")
	}
	requireVisible("after a refused reconnect receipt")

	host.must(delivery.MCPServersReconnect, request, key)
	waitForSignal(t, gate.arrived, "the accepted reconnect transport")
	release()
	host.awaitTools(serverName, ready)

	_, releaseReplay := blockTransport()
	defer releaseReplay()
	host.must(delivery.MCPServersReconnect, request, key)
	requireVisible("after replaying the accepted reconnect")
}

func TestShutdownCancelsTheMCPHandshake(t *testing.T) {
	arrived, canceled := make(chan struct{}), make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		if _, err := io.Copy(io.Discard, req.Body); err != nil {
			return
		}
		close(arrived)
		select {
		case <-req.Context().Done():
			close(canceled)
		case <-release:
		}
	}))
	t.Cleanup(upstream.Close)
	host := poMCPOpen(t, testRuntimeConfig(t))
	installExternalConnector(host)
	host.createUserServer(protocol.MCPServerDraft{
		Name: "pending-handshake", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: upstream.URL},
		HandshakeMS: 300_000,
	}, fixtureCommandKey("connect-before-shutdown"))
	waitForSignal(t, arrived, "the pending MCP handshake")
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	if err := host.Shutdown(ctx); err != nil {
		t.Fatalf("shut down during MCP handshake: %v", err)
	}
	waitForSignal(t, canceled, "the server to observe handshake cancellation")
}

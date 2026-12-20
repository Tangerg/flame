package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMCPReconciliationPreservesAnAdmittedAuthorization(t *testing.T) {
	handler := poMCPRemoteHandler(t, "record")
	entered, release := make(chan struct{}), make(chan struct{})
	retired := make(chan struct{})
	observed := sync.OnceFunc(func() { close(entered) })
	finish := sync.OnceFunc(func() { close(release) })
	observeRetirement := sync.OnceFunc(func() { close(retired) })
	defer finish()
	var hold atomic.Bool
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodDelete {
			observeRetirement()
		}
		if hold.Load() && req.Method == http.MethodPost {
			observed()
			select {
			case <-release:
			case <-req.Context().Done():
				return
			}
		}
		handler.ServeHTTP(w, req)
	}))
	t.Cleanup(remote.Close)

	r := poMCPOpen(t, testRuntimeConfig(t))
	connector := installExternalConnector(r)
	server := r.createUserServer(protocol.MCPServerDraft{
		Name: "authorization-reconcile", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote.URL},
		HandshakeMS: 5000,
	}, "create-server-for-reconciliation")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })

	hold.Store(true)
	ref := r.must(delivery.MCPAuthorizationAttemptsCreate, r.serverTarget(server), "authorize-during-reconciliation").(*protocol.MCPAuthorization)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatalf("authorization did not open its transport: %v", ctx.Err())
	}
	requireMCPRecordTool(t, r, server)

	installation, err := identity.ParseInstallation(connector.ID)
	if err != nil {
		t.Fatal(err)
	}
	origin, err := mcpserver.InstallationOrigin(installation)
	if err != nil {
		t.Fatal(err)
	}
	if len(connector.Details.Servers) != 1 {
		t.Fatalf("expected a single Connector backend: %+v", connector.Details.Servers)
	}
	id, err := mcpserver.NewID(origin, testsupport.ServerName(connector.Details.Servers[0].ID))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.application.delivery.MCP.ReconcileInstallation(ctx, []mcpserver.ID{id}); err != nil {
		t.Fatal(err)
	}
	finish()

	if attempt := awaitMCPAuthorization(t, r, ref.ID); attempt.State != protocol.MCPAuthorizationConnected {
		t.Fatalf("the same configuration interrupted its accepted authorization: %+v", attempt)
	}
	select {
	case <-retired:
	case <-ctx.Done():
		t.Fatalf("the replaced session was not retired: %v", ctx.Err())
	}
	requireMCPRecordTool(t, r, server)
}

func TestMCPFailedAuthorizationPreservesConnectedTools(t *testing.T) {
	const sessionHeader = "Mcp-Session-Id"
	handler := poMCPRemoteHandler(t, "record")
	var refuseHandshake atomic.Bool
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost && req.Header.Get(sessionHeader) == "" && refuseHandshake.Load() {
			http.Error(w, "authorization transport refused", http.StatusServiceUnavailable)
			return
		}
		handler.ServeHTTP(w, req)
	}))
	t.Cleanup(remote.Close)

	r := poMCPOpen(t, testRuntimeConfig(t))
	installExternalConnector(r)
	server := r.createUserServer(protocol.MCPServerDraft{
		Name: "authorization-failure", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote.URL},
		HandshakeMS: 5000,
	}, "create-server-for-failed-authorization")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })

	refuseHandshake.Store(true)
	ref := r.must(delivery.MCPAuthorizationAttemptsCreate, r.serverTarget(server), "authorize-and-refuse-transport").(*protocol.MCPAuthorization)
	if attempt := awaitMCPAuthorization(t, r, ref.ID); attempt.State != protocol.MCPAuthorizationFailed {
		t.Fatalf("authorization did not record the transport refusal: %+v", attempt)
	}
	requireMCPRecordTool(t, r, server)
}

func requireMCPRecordTool(t *testing.T, r *poMCPRuntime, server string) {
	t.Helper()
	catalog := r.must(delivery.MCPServersList, protocol.ListMCPServersRequest{}, "").(*protocol.Page[protocol.MCPServer])
	var state protocol.MCPServerState
	for _, entry := range catalog.Data {
		if entry.ID == server {
			state = entry.State
			break
		}
	}
	if state != protocol.MCPServerReady {
		t.Fatalf("authorization changed the connection status to %q", state)
	}
	tools := r.must(delivery.MCPToolsList, protocol.ListMCPToolsRequest{ServerID: server}, "").(*protocol.Page[protocol.MCPTool])
	if len(tools.Data) != 1 || tools.Data[0].Name != "record" {
		t.Fatalf("authorization withdrew the connected server's tools: %+v", tools.Data)
	}
}

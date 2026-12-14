package runtime

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestRuntimeRestartPreservesMCPResourceChanges(t *testing.T) {
	config := isolatedConfig(t)
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer endpoint.Close()
	runtime := openTestRuntime(t, config)
	const credential = "Bearer resource-credential"
	id := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginUser}, Name: "managed"}
	if err := runtime.CreateMCPServer(t.Context(), protocol.MCPServerCandidate{
		Name:        id.Name,
		Enabled:     false,
		Description: "resource-owned configuration",
		Connection: protocol.MCPConnectionInput{
			Type: protocol.MCPTransportStreamableHTTP,
			URL:  endpoint.URL + "/stored",
			Authorization: &protocol.MCPAuthorizationChange{
				Type: protocol.MCPSecretSet, Value: credential,
			},
		},
		HandshakeSeconds: 0,
	}, protocol.CommandOptions{IdempotencyKey: "create-managed-server"}); err != nil {
		t.Fatal(err)
	}
	userServers := func(rt *Runtime) []protocol.MCPServer {
		t.Helper()
		page, err := rt.ListMCPServers(t.Context(), protocol.CallOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(page.Data, func(server protocol.MCPServer) bool {
			return server.ID.Origin.Type == protocol.MCPOriginInstallation
		})
	}
	beforeRestart := userServers(runtime)
	index := slices.IndexFunc(beforeRestart, func(server protocol.MCPServer) bool { return server.ID == id })
	if index < 0 {
		t.Fatalf("server %v missing after creation", id)
	}
	created := beforeRestart[index]
	if masked := created.Connection.AuthorizationMasked; masked == "" || strings.Contains(masked, credential) {
		t.Fatal("server query did not mask the authorization")
	}
	t.Setenv("FLAME_MCP_SERVERS", "managed="+endpoint.URL+"/environment")
	t.Setenv("FLAME_MCP_MANAGED_TOKEN", "environment-credential")
	reopened := restartRuntime(t, runtime, config)
	servers := userServers(reopened)
	if len(servers) != 1 {
		t.Fatalf("servers after restart = %+v", servers)
	}
	stored := servers[0]
	if stored.ID != id || stored.Status.Type != protocol.MCPServerDisabled ||
		stored.Revision == "" || stored.Revision != created.Revision ||
		stored.Description != created.Description || stored.Connection.URL != created.Connection.URL ||
		stored.Connection.AuthorizationMasked != created.Connection.AuthorizationMasked {
		t.Fatalf("restart changed resource configuration: got %+v, want %+v", stored, created)
	}
	if err := reopened.DeleteMCPServer(t.Context(), protocol.MCPDirectoryTarget{Server: id, ExpectedRevision: stored.Revision}, protocol.CommandOptions{
		IdempotencyKey: "delete-managed-server",
	}); err != nil {
		t.Fatal(err)
	}
	if servers := userServers(reopened); len(servers) != 0 {
		t.Fatalf("servers after deletion = %+v", servers)
	}
	afterDeletion := restartRuntime(t, reopened, config)
	if servers := userServers(afterDeletion); len(servers) != 0 {
		t.Fatalf("restart resurrected deleted MCP resources: %+v", servers)
	}
}

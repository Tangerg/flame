package runtime

import (
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"reflect"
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
	created, err := runtime.CreateMCPServer(t.Context(), protocol.MCPServerDraft{
		Name:        "managed",
		Enabled:     false,
		Description: "resource-owned configuration",
		Connection: protocol.MCPConnectionWrite{
			Transport: protocol.MCPTransportHTTP, URL: endpoint.URL + "/stored",
			Authorization: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new(credential)},
		}, HandshakeMS: 5001,
	}, protocol.CommandOptions{IdempotencyKey: "fixture-command-create-managed-server"})
	if err != nil {
		t.Fatal(err)
	}
	userServers := func(rt *Runtime) []protocol.MCPServer {
		t.Helper()
		page, err := rt.ListMCPServers(t.Context(), protocol.ListMCPServersRequest{Origin: protocol.MCPOriginUser})
		if err != nil {
			t.Fatal(err)
		}
		return page.Data
	}
	beforeRestart := userServers(runtime)
	encoded, err := json.Marshal(created)
	if err != nil || strings.Contains(string(encoded), credential) || created.Connection.Authorization == nil || !created.Connection.Authorization.Configured {
		t.Fatalf("saved credential was not safely projected: %v", err)
	}
	if len(beforeRestart) != 1 || !reflect.DeepEqual(beforeRestart[0], *created) || created.Name != "managed" || created.ID == "" || created.Version == "" || created.HandshakeMS != 5001 || created.State != protocol.MCPServerDisabled {
		t.Fatalf("creation and catalog disagree: %+v, %+v", created, beforeRestart)
	}
	t.Setenv("FLAME_MCP_SERVERS", "managed="+endpoint.URL+"/environment")
	t.Setenv("FLAME_MCP_MANAGED_TOKEN", "environment-credential")
	reopened := restartRuntime(t, runtime, config)
	servers := userServers(reopened)
	if len(servers) != 1 {
		t.Fatalf("servers after restart = %+v", servers)
	}
	stored := servers[0]
	if !reflect.DeepEqual(stored, *created) {
		t.Fatalf("restart changed resource configuration: got %+v, want %+v", stored, created)
	}
	if _, err := reopened.DeleteMCPServer(t.Context(), protocol.MCPServerTarget{ServerID: stored.ID, Version: stored.Version}, protocol.CommandOptions{
		IdempotencyKey: "fixture-command-delete-managed-server",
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

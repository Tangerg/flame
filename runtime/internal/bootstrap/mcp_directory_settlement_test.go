package bootstrap

import (
	"errors"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMCPExternalWritesRequireCallerIdentity(t *testing.T) {
	url := poMCPRemote(t, "record")
	cfg := testRuntimeConfig(t)
	host := poMCPOpen(t, cfg)
	connector := installExternalConnector(host)
	candidate := protocol.MCPServerDraft{
		Name: "managed-transport", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: url},
		HandshakeMS: 5000,
	}
	server := host.createUserServer(candidate, "create-managed-transport")
	host.awaitTools(server, toolCount(1))
	withoutKey := func(method delivery.Name, request any) {
		t.Helper()
		result := host.Endpoint().Invoke(t.Context(), method, request, protocol.CommandOptions{})
		if !errors.Is(result.Failure, protocol.ErrInvalidParams) {
			t.Errorf("%s without a key = %+v, %v; want invalid params", method, result.Value, result.Failure)
		}
	}
	exists := func(name string) bool {
		t.Helper()
		page := host.must(delivery.MCPServersList, protocol.ListMCPServersRequest{}, "").(*protocol.Page[protocol.MCPServer])
		for _, entry := range page.Data {
			if entry.Name == name {
				return true
			}
		}
		return false
	}

	originalName := candidate.Name
	candidate.Name = "unkeyed-server"
	withoutKey(delivery.MCPServersCreate, candidate)
	if exists(candidate.Name) {
		t.Error("creation without a key changed the connector directory")
	}
	target := host.serverTarget(server)
	withoutKey(delivery.MCPServersUpdate, protocol.UpdateMCPServerRequest{
		MCPServerTarget: target, Description: new("unkeyed description"),
	})
	if updated := host.serverTarget(server); updated.Version != target.Version {
		t.Error("update without a key changed the directory revision")
	}

	withoutKey(delivery.MCPAuthorizationAttemptsCreate, host.serverTarget(server))
	store := connectorStore(t, cfg.stores.DataDirectory, connector.ID)
	var attempts int
	if err := store.QueryRowContext(t.Context(), `SELECT count(*) FROM attempts WHERE name=?`, originalName).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if attempts != 0 {
		t.Errorf("authorization without a key recorded %d connector attempts", attempts)
	}

	withoutKey(delivery.MCPServersDelete, host.serverTarget(server))
	if !exists(originalName) {
		t.Error("deletion without a key withdrew the server")
	}
}

func TestCommittedMCPWithdrawalDetachesToolsEvenIfLocalSettlementFails(t *testing.T) {
	scenarios := []struct {
		name        string
		triggerName string
		trigger     string
		method      delivery.Name
		request     func(protocol.MCPServerTarget) any
		removed     bool
	}{
		{
			name: "disable", triggerName: "withhold_directory_receipt",
			trigger: `CREATE TRIGGER withhold_directory_receipt BEFORE UPDATE OF payload ON idempotency_records
				WHEN OLD.key = '` + fixtureCommandKey("withdraw-server") + `'
				BEGIN SELECT RAISE(ABORT, 'withheld directory receipt'); END`,
			method: delivery.MCPServersUpdate,
			request: func(target protocol.MCPServerTarget) any {
				return protocol.UpdateMCPServerRequest{MCPServerTarget: target, Enabled: new(false)}
			},
		},
		{
			name: "remove", triggerName: "withhold_grant_removal",
			trigger: `CREATE TRIGGER withhold_grant_removal BEFORE DELETE ON mcp_launch_grants
				BEGIN SELECT RAISE(ABORT, 'withheld grant removal'); END`,
			method: delivery.MCPServersDelete,
			request: func(target protocol.MCPServerTarget) any {
				return target
			},
			removed: true,
		},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			url := poMCPRemote(t, "record")
			cfg := testRuntimeConfig(t)
			runtime := poMCPOpen(t, cfg)
			installExternalConnector(runtime)
			serverName := runtime.createUserServer(protocol.MCPServerDraft{
				Name: "grant-cleanup-failure", Enabled: true,
				Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: url},
				HandshakeMS: 5000,
			}, "create-before-withdrawal")
			runtime.awaitTools(serverName, toolCount(1))
			request := scenario.request(runtime.serverTarget(serverName))
			execRuntimeSQL(t, cfg.stores.DataDirectory, scenario.trigger)

			options := protocol.CommandOptions{
				IdempotencyKey: fixtureCommandKey("withdraw-server")}
			result := runtime.Endpoint().Invoke(t.Context(), scenario.method, request, options)
			if result.Receipt == nil || !errors.Is(result.Failure, protocol.ErrDispatchUnconfirmed) {
				t.Fatalf("withdrawal hid the local storage failure: %+v", result)
			}
			catalog := runtime.must(delivery.MCPServersList, protocol.ListMCPServersRequest{}, "").(*protocol.Page[protocol.MCPServer])
			found := false
			for _, stored := range catalog.Data {
				if stored.Name == serverName {
					found = true
					if stored.State != protocol.MCPServerDisabled {
						t.Fatalf("the connector did not commit the disable: %+v", stored)
					}
				}
			}
			if found == scenario.removed {
				t.Fatalf("stored server present = %t after %s", found, scenario.method)
			}
			if tools := runtime.toolsFrom(serverName); len(tools) != 0 {
				t.Errorf("withdrawn MCP server still advertises %d tools", len(tools))
			}

			execRuntimeSQL(t, cfg.stores.DataDirectory, "DROP TRIGGER "+scenario.triggerName)
			result = runtime.Endpoint().Invoke(t.Context(), scenario.method, request, options)
			if result.Failure != nil {
				t.Fatalf("recovery failed: %v", result.Failure)
			}
			if scenario.removed {
				removed, ok := result.Value.(*protocol.Removed)
				if !ok || removed.ID != serverName || removed.RemovedAt.IsZero() {
					t.Fatalf("invalid removal receipt: %+v", result.Value)
				}
			} else if server, ok := result.Value.(*protocol.MCPServer); !ok || server.Name != serverName || server.Enabled || server.State != protocol.MCPServerDisabled || server.Version != runtime.serverTarget(serverName).Version {
				t.Fatalf("original withdrawal after settlement resumed = %+v, %v", result.Value, result.Failure)
			}
		})
	}
}

func TestMCPReplacementLaunchUsesTheConnectorReceipt(t *testing.T) {
	original := poMCPRemote(t, "original")
	replacement := poMCPRemote(t, "replacement")
	cfg := testRuntimeConfig(t)
	host := poMCPOpen(t, cfg)
	installExternalConnector(host)
	id := host.createUserServer(protocol.MCPServerDraft{
		Name: "replace-transport", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: original},
		HandshakeMS: 5000,
	}, "create-original-transport")
	expectTool := func(name string) {
		t.Helper()
		host.awaitTools(id, onlyTool(name))
	}
	expectTool("original")

	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	change := protocol.UpdateMCPServerRequest{
		MCPServerTarget: host.serverTarget(id), Connection: &protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: replacement},
	}
	const key = "replace-original-transport"
	result := host.Endpoint().Invoke(t.Context(), delivery.MCPServersUpdate, change, protocol.CommandOptions{IdempotencyKey: key})
	if result.Receipt == nil || !errors.Is(result.Failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("the unconfirmed public acknowledgement = %+v", result)
	}
	expectTool("replacement")

	allowReceipt()
	host.must(delivery.MCPServersUpdate, change, key)
	expectTool("replacement")
}

func TestMCPRestoresEachServerWithItsOwnGrant(t *testing.T) {
	servers := []struct{ name, url string }{
		{"first", poMCPRemote(t, "first")},
		{"second", poMCPRemote(t, "second")},
	}
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installExternalConnector(r)
	for _, server := range servers {
		r.createUserServer(protocol.MCPServerDraft{
			Name: server.name, Enabled: true, HandshakeMS: 5000,
			Connection: protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: server.url},
		}, fixtureCommandKey("create-"+server.name))
		r.awaitTool(server.name, server.name)
	}
	before := r.serverTarget("second")
	r.close()
	execRuntimeSQL(t, cfg.stores.DataDirectory, "DELETE FROM mcp_launch_grants WHERE server='first'")
	reopenTestStores(t, &cfg)
	r = poMCPOpen(t, cfg)
	if got := r.serverTarget("second"); got != before {
		t.Fatalf("unrelated launch grant changed server: got %+v, want %+v", got, before)
	}
	r.awaitTool("second", "second")
	if tools, err := r.api.toolsFrom(t.Context(), "first"); err != nil || len(tools) != 0 {
		t.Fatalf("tools of a server without its grant = %+v, %v", tools, err)
	}
}

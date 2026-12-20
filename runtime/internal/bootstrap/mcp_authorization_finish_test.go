package bootstrap

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	connectormcp "github.com/Tangerg/flame/sdk/go/plugin/mcpconnector"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMCPAuthorizationFinishesWithoutAnObserver(t *testing.T) {
	source, withheld := connectorWithLostFinish(t)
	remote := poMCPRemote(t, "record")
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := r.createUserServer(protocol.MCPServerDraft{
		Name: "authorization-finish", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote},
		HandshakeMS: 5000,
	}, fixtureCommandKey("create-finish-server"))
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })
	request := r.serverTarget(server)
	ref := r.must(delivery.MCPAuthorizationAttemptsCreate, request, "begin-finish-without-observer").(*protocol.MCPAuthorization)

	path := filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "external-servers.db")
	db, err := persistencefixture.OpenExistingSQL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	awaitPrivateAuthorizationSuccess(t, db, "SELECT status FROM attempts WHERE id=?", ref.ID)
	if _, err := os.Stat(withheld); err != nil {
		t.Fatalf("the original finish request was not withheld: %v", err)
	}
}

func connectorWithLostFinish(t *testing.T) (source, evidence string) {
	t.Helper()
	methods, err := connectormcp.NewMethods()
	if err != nil {
		t.Fatal(err)
	}
	return probeFirstParty(t, "mcp", messageFault{method: methods.Finish.Method().Name(), mode: "request"})
}

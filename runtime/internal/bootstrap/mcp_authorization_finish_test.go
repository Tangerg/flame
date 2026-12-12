package bootstrap

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	connectormcp "github.com/Tangerg/flame/sdk/go/plugin/mcpconnector"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMCPAuthorizationFinishesWithoutAnObserver(t *testing.T) {
	source, withheld := connectorWithLostFinish(t)
	remote := poMCPRemote(t, "record")
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := r.createUserServer(protocol.MCPServerCandidate{
		Name: "authorization-finish", Enabled: true,
		Connection:       protocol.MCPConnectionInput{Type: protocol.MCPTransportStreamableHTTP, URL: remote},
		HandshakeSeconds: 0,
	}, "create-finish-server")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })
	request := protocol.CreateMCPAuthorizationAttemptRequest{Server: server}
	ref := r.must(delivery.MCPAuthorizationAttemptsCreate, request, "begin-finish-without-observer").(*protocol.MCPAuthorizationAttemptRef)

	path := filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "external-servers.db")
	db, err := persistencefixture.OpenExistingSQL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	awaitAuthorizationOutcome(t, db, "SELECT status FROM attempts WHERE id=?", ref.AttemptID, mcpconnector.Succeeded)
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
	source = filepath.Join(t.TempDir(), "mcp")
	if err := os.CopyFS(source, os.DirFS(filepath.Join(firstPartyPackages, "mcp"))); err != nil {
		t.Fatal(err)
	}
	evidence = filepath.Join(t.TempDir(), "finish-request.json")
	build := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-ldflags=-s -w", "-o", filepath.Join(source, "bin", "message-loss"), "./testdata/managed-message-loss")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build message-loss fixture: %v\n%s", err, output)
	}
	replaceManagedBackend(t, source, map[string]any{"id": "connector", "runtime": "native", "entry": "bin/message-loss", "args": []string{evidence, "./bin/connector", methods.Finish.Method().Name(), "", "request"}})
	authorPluginPackage(t, source)
	return source, evidence
}

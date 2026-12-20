package bootstrap

import (
	"database/sql/driver"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	modernsqlite "modernc.org/sqlite"
)

const (
	directoryCrashHome     = "FLAME_TEST_MCP_DIRECTORY_CRASH_HOME"
	directoryCrashRunner   = "FLAME_TEST_MCP_DIRECTORY_CRASH_RUNNER"
	directoryCrashEndpoint = "FLAME_TEST_MCP_DIRECTORY_CRASH_ENDPOINT"
	directoryCrashServer   = "create-before-grant-confirmation"
	directoryCrashKey      = "test-command-create-with-new-grant"
)

func TestExternalDirectoryCrashChild(t *testing.T) {
	home := os.Getenv(directoryCrashHome)
	if home == "" {
		return
	}
	if err := modernsqlite.RegisterScalarFunction("test_mcp_directory_crash", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfigAt(t, home, os.Getenv(directoryCrashRunner))
	host := poMCPOpen(t, cfg)
	installExternalConnector(host)

	questionCrashDatabase(t, home, `CREATE TRIGGER interrupt_mcp_grant_confirmation
		BEFORE UPDATE OF proposal ON mcp_launch_grants
		WHEN OLD.proposal IS NOT NULL AND NEW.proposal IS NULL
		BEGIN SELECT test_mcp_directory_crash(); END`)
	result := host.Endpoint().Invoke(t.Context(), delivery.MCPServersCreate, directoryCrashCandidate(os.Getenv(directoryCrashEndpoint)), protocol.CommandOptions{IdempotencyKey: directoryCrashKey})
	t.Fatalf("grant confirmation crash was not reached: %+v (%v)", result, errors.Unwrap(result.Failure))
}

func TestMCPDirectoryRecoversTheOriginalDirectoryReceiptAfterAbruptExit(t *testing.T) {
	home := disttest.TempDirectory(t)
	runnerDir := disttest.TempDirectory(t)
	testsupport.StartRecoveryRunner(t, testsupport.CurrentDistribution(t), runnerDir)
	remote := poMCPRemote(t, "record")
	requireCrash(t, "TestExternalDirectoryCrashChild", directoryCrashHome+"="+home,
		directoryCrashRunner+"="+runnerDir, directoryCrashEndpoint+"="+remote)
	questionCrashDatabase(t, home, "DROP TRIGGER interrupt_mcp_grant_confirmation")

	cfg := testRuntimeConfigAt(t, home, runnerDir)
	restored := poMCPOpen(t, cfg)
	id := userServerKey(directoryCrashServer)
	const newerDescription = "updated after directory recovery"
	assertDescription := func(expected string) {
		t.Helper()
		page, err := restored.api.query[*protocol.Page[protocol.MCPServer]](t.Context(), "mcp.servers", protocol.ListMCPServersRequest{})
		if err != nil {
			t.Fatalf("list servers after connector acceptance: %v", err)
		}
		if !slices.ContainsFunc(page.Data, func(server protocol.MCPServer) bool {
			return server.ID == id && server.Connection.URL == remote && server.Description == expected
		}) {
			t.Fatalf("restored directory = %+v, want %v with description %q", page.Data, id, expected)
		}
	}
	assertDescription("")
	restored.poMCPTools(&id, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })
	originalVersion := restored.serverTarget(id).Version
	replayCreate := func() {
		t.Helper()
		original := restored.Endpoint().Invoke(t.Context(), delivery.MCPServersCreate, directoryCrashCandidate(remote), protocol.CommandOptions{IdempotencyKey: directoryCrashKey})
		server, ok := original.Value.(*protocol.MCPServer)
		if original.Failure != nil || !ok || server.ID != id || server.Version != originalVersion || server.Description != "" || server.Connection.URL != remote {
			t.Fatalf("original create after the connector committed = %+v, %v", original.Value, original.Failure)
		}
	}
	replayCreate()
	restored.must(delivery.MCPServersUpdate, protocol.UpdateMCPServerRequest{MCPServerTarget: restored.serverTarget(id), Description: new(newerDescription)}, fixtureCommandKey("update-after-recovery"))
	replayCreate()
	assertDescription(newerDescription)
}

func directoryCrashCandidate(url string) protocol.MCPServerDraft {
	return protocol.MCPServerDraft{
		Name: directoryCrashServer, Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: url},
		HandshakeMS: 5000,
	}
}

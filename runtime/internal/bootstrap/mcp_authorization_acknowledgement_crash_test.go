package bootstrap

import (
	"database/sql"
	"database/sql/driver"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	modernsqlite "modernc.org/sqlite"
)

const (
	authorizationAckCrashHome   = "FLAME_TEST_MCP_AUTH_ACK_HOME"
	authorizationAckCrashRunner = "FLAME_TEST_MCP_AUTH_ACK_RUNNER"
	authorizationAckCrashRemote = "FLAME_TEST_MCP_AUTH_ACK_REMOTE"
	authorizationAckCrashKey    = "start-original-authorization"
	authorizationAckFixture     = "original-authorization.json"
	authorizationAckServer      = "authorization-fixture"
)

func TestMCPAuthorizationAcknowledgementCrashChild(t *testing.T) {
	home := os.Getenv(authorizationAckCrashHome)
	if home == "" {
		return
	}
	if err := modernsqlite.RegisterScalarFunction("test_mcp_authorization_ack_crash", 1,
		func(_ *modernsqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			body, ok := args[0].([]byte)
			if !ok {
				return nil, fmt.Errorf("expected a serialized acknowledgement, got %T", args[0])
			}
			if err := os.WriteFile(filepath.Join(home, authorizationAckFixture), body, 0600); err != nil {
				return nil, err
			}
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, testRuntimeConfigAt(t, home, os.Getenv(authorizationAckCrashRunner)))
	installExternalConnector(r)
	server := r.createUserServer(protocol.MCPServerDraft{
		Name: authorizationAckServer, Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: os.Getenv(authorizationAckCrashRemote)},
		HandshakeMS: 5000,
	}, "create-authorization-fixture")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })
	questionCrashDatabase(t, home, `CREATE TRIGGER interrupt_mcp_authorization_acknowledgement
		BEFORE UPDATE OF payload ON idempotency_records
		WHEN OLD.key = '`+authorizationAckCrashKey+`' AND NEW.kind = 'response'
		BEGIN SELECT test_mcp_authorization_ack_crash(NEW.payload); END`)
	result := r.Endpoint().Invoke(t.Context(), delivery.MCPAuthorizationAttemptsCreate, r.serverTarget(server), protocol.CommandOptions{IdempotencyKey: authorizationAckCrashKey})
	t.Fatalf("authorization did not stop before acknowledging: %v", result.Failure)
}

func TestMCPAuthorizationAcknowledgementRecoversTheOriginalAttempt(t *testing.T) {
	home, runnerDir := crashMCPAuthorization(t, "TestMCPAuthorizationAcknowledgementCrashChild")
	questionCrashDatabase(t, home, "DROP TRIGGER interrupt_mcp_authorization_acknowledgement")
	body, err := os.ReadFile(filepath.Join(home, authorizationAckFixture))
	if err != nil {
		t.Fatal(err)
	}
	var original struct {
		Value protocol.MCPAuthorization `json:"value"`
	}
	if err := json.Unmarshal(body, &original, json.RejectUnknownMembers(true)); err != nil || original.Value.ID == "" {
		t.Fatalf("original attempt receipt = %+v, %v", original.Value, err)
	}
	r := poMCPOpen(t, testRuntimeConfigAt(t, home, runnerDir))
	server := userServerKey(authorizationAckServer)
	request := r.serverTarget(server)
	value := r.must(delivery.MCPAuthorizationAttemptsCreate, request, authorizationAckCrashKey).(*protocol.MCPAuthorization)
	if *value != original.Value {
		t.Fatalf("recovered authorization acknowledged %q, want %q", value.ID, original.Value.ID)
	}
	attempt := awaitMCPAuthorization(t, r, original.Value.ID)
	if attempt.ID != original.Value.ID || attempt.ServerID != server ||
		attempt.State != protocol.MCPAuthorizationFailed || attempt.Problem == nil || attempt.Problem.Code != "effect_unresolved" {
		t.Fatalf("connector did not recover the interrupted attempt: %+v", attempt)
	}
}

func TestMCPAuthorizationRetryPreservesTheAttemptWhileItsStatusIsUnavailable(t *testing.T) {
	remote := poMCPRemote(t, "record")
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	connector := installExternalConnector(r)
	server := r.createUserServer(protocol.MCPServerDraft{
		Name: authorizationAckServer, Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote},
		HandshakeMS: 5000,
	}, "create-authorization-fixture")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })

	request := r.serverTarget(server)
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	initial := r.Endpoint().Invoke(t.Context(), delivery.MCPAuthorizationAttemptsCreate, request, protocol.CommandOptions{IdempotencyKey: authorizationAckCrashKey})
	if initial.Receipt == nil || !errors.Is(initial.Failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("unacknowledged authorization = %+v", initial)
	}
	allowReceipt()

	store := authorizationCrashStore(t, filepath.Join(cfg.stores.DataDirectory, "plugins", "data", connector.ID, "external-servers.db"))
	var original string
	if err := store.QueryRowContext(t.Context(), `SELECT id FROM attempts WHERE name=?`, authorizationAckServer).Scan(&original); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ExecContext(t.Context(), `ALTER TABLE attempts RENAME COLUMN started TO unavailable_started`); err != nil {
		t.Fatal(err)
	}
	interrupted := r.Endpoint().Invoke(t.Context(), delivery.MCPAuthorizationAttemptsCreate, request, protocol.CommandOptions{IdempotencyKey: authorizationAckCrashKey})
	if _, err := store.ExecContext(t.Context(), `ALTER TABLE attempts RENAME COLUMN unavailable_started TO started`); err != nil {
		t.Fatal(err)
	}
	if interrupted.Receipt == nil || !errors.Is(interrupted.Failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("status read failure settled the original command: %+v", interrupted)
	}

	accepted := r.must(delivery.MCPAuthorizationAttemptsCreate, request, authorizationAckCrashKey).(*protocol.MCPAuthorization)
	if accepted.ID != original {
		t.Fatalf("retry acknowledged %q, want %q", accepted.ID, original)
	}
	attempt := awaitMCPAuthorization(t, r, accepted.ID)
	if attempt.ServerID != server || attempt.State != protocol.MCPAuthorizationConnected {
		t.Fatalf("recovered launch did not settle the accepted authorization: %+v", attempt)
	}
}

const unacceptedAuthorizationStore = "unaccepted-authorization-store"

func TestMCPAuthorizationUnacceptedStartCrashChild(t *testing.T) {
	home := os.Getenv(authorizationAckCrashHome)
	if home == "" {
		return
	}
	r := poMCPOpen(t, testRuntimeConfigAt(t, home, os.Getenv(authorizationAckCrashRunner)))
	connector := installExternalConnector(r)
	server := r.createUserServer(protocol.MCPServerDraft{
		Name: authorizationAckServer, Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: os.Getenv(authorizationAckCrashRemote)},
		HandshakeMS: 5000,
	}, "create-authorization-fixture")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })
	path := filepath.Join(home, "plugins", "data", connector.ID, "external-servers.db")
	store := authorizationCrashStore(t, path)
	if _, err := store.ExecContext(t.Context(), `CREATE TRIGGER refuse_test_authorization_start
		BEFORE INSERT ON attempts
		BEGIN SELECT RAISE(ABORT, 'refuse authorization before recording its receipt'); END`); err != nil {
		t.Fatal(err)
	}
	request := r.serverTarget(server)
	result := r.Endpoint().Invoke(t.Context(), delivery.MCPAuthorizationAttemptsCreate, request, protocol.CommandOptions{IdempotencyKey: authorizationAckCrashKey})
	if result.Receipt == nil || !errors.Is(result.Failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("interrupted authorization = %+v", result)
	}
	if err := os.WriteFile(filepath.Join(home, unacceptedAuthorizationStore), []byte(path), 0600); err != nil {
		t.Fatal(err)
	}
	os.Exit(commandCrashExit)
}

func TestMCPAuthorizationSettlesAnUnacceptedStartAfterRestart(t *testing.T) {
	home, runnerDir := crashMCPAuthorization(t, "TestMCPAuthorizationUnacceptedStartCrashChild")
	path, err := os.ReadFile(filepath.Join(home, unacceptedAuthorizationStore))
	if err != nil {
		t.Fatal(err)
	}
	store := authorizationCrashStore(t, string(path))
	if _, err := store.ExecContext(t.Context(), "DROP TRIGGER refuse_test_authorization_start"); err != nil {
		t.Fatal(err)
	}
	assertAttempts := func(want int) {
		t.Helper()
		var count int
		err := store.QueryRowContext(t.Context(), "SELECT count(*) FROM attempts").Scan(&count)
		if err != nil || count != want {
			t.Fatalf("connector recorded %d attempts, want %d: %v", count, want, err)
		}
	}
	assertAttempts(0)
	cfg := testRuntimeConfigAt(t, home, runnerDir)
	starts, err := cfg.stores.MCPServers.PendingAuthorizationStarts(t.Context())
	if err != nil || len(starts) != 1 {
		t.Fatalf("interrupted start was not retained: %v, %v", starts, err)
	}
	r := poMCPOpen(t, cfg)
	server := userServerKey(authorizationAckServer)
	request := r.serverTarget(server)
	retry := func() {
		t.Helper()
		result := r.Endpoint().Invoke(t.Context(), delivery.MCPAuthorizationAttemptsCreate, request, protocol.CommandOptions{IdempotencyKey: authorizationAckCrashKey})
		if !errors.Is(result.Failure, protocol.ErrCommandRetired) {
			t.Fatalf("original authorization should have a terminal retirement receipt: %+v", result)
		}
	}
	retry()
	assertAttempts(0)
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })
	fresh := r.must(delivery.MCPAuthorizationAttemptsCreate, request, "start-fresh-authorization").(*protocol.MCPAuthorization)
	if attempt := awaitMCPAuthorization(t, r, fresh.ID); attempt.State != protocol.MCPAuthorizationConnected {
		t.Fatalf("fresh authorization failed after retirement: %+v", attempt)
	}
	retry()
	assertAttempts(1)
}

func authorizationCrashStore(t *testing.T, path string) *sql.DB {
	t.Helper()
	store, err := persistencefixture.OpenExistingSQL(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func crashMCPAuthorization(t *testing.T, childTest string) (home, runnerDir string) {
	t.Helper()
	home, runnerDir = disttest.TempDirectory(t), disttest.TempDirectory(t)
	testsupport.StartRecoveryRunner(t, testsupport.CurrentDistribution(t), runnerDir)
	remote := poMCPRemote(t, "record")
	requireCrash(t, childTest, authorizationAckCrashHome+"="+home,
		authorizationAckCrashRunner+"="+runnerDir, authorizationAckCrashRemote+"="+remote)
	return home, runnerDir
}

package bootstrap

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMCPAuthorizationDeliversRecordedOutcomeBeforeRetiringItsEpoch(t *testing.T) {
	remote := poMCPRemote(t, "record")
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := installExternalConnector(r)
	server := r.createUserServer(protocol.MCPServerCandidate{
		Name: "durable-authorization-finish", Enabled: true,
		Connection:       protocol.MCPConnectionInput{Type: protocol.MCPTransportStreamableHTTP, URL: remote},
		HandshakeSeconds: 0,
	}, "create-durable-finish-server")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 1 && tools[0].Name == "record" })

	ownerPath := filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "external-servers.db")
	owner, err := persistencefixture.OpenExistingSQL(ownerPath)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	if _, err := owner.ExecContext(t.Context(), `CREATE TRIGGER postpone_test_authorization_finish
		BEFORE UPDATE OF status ON attempts WHEN NEW.status='succeeded'
		BEGIN SELECT RAISE(ABORT, 'postpone the authorization outcome'); END`); err != nil {
		t.Fatal(err)
	}

	request := protocol.CreateMCPAuthorizationAttemptRequest{Server: server}
	ref := r.must(delivery.MCPAuthorizationAttemptsCreate, request, "begin-durable-finish").(*protocol.MCPAuthorizationAttemptRef)
	runtimeStore, err := persistencefixture.OpenRawSQL(cfg.stores.DataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	defer runtimeStore.Close()
	awaitPrivateAuthorizationSuccess(t, runtimeStore, `SELECT outcome FROM pending_mcp_authorization_finishes WHERE attempt=?`, ref.AttemptID)
	r.close()
	if _, err := owner.ExecContext(t.Context(), "DROP TRIGGER postpone_test_authorization_finish"); err != nil {
		t.Fatal(err)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	awaitPrivateAuthorizationSuccess(t, owner, `SELECT status FROM attempts WHERE id=?`, ref.AttemptID)
	attempt, err := r.api.GetMCPAuthorizationAttempt(t.Context(), ref.AttemptID)
	if err != nil || attempt.Status.Type != protocol.MCPAuthorizationAttemptSucceeded {
		t.Fatalf("recorded result after restart = %+v, %v", attempt, err)
	}
}

// Prove delivery or durable capture before any public attempt read.
func awaitPrivateAuthorizationSuccess(t *testing.T, db *sql.DB, query, id string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	for {
		var outcome mcpconnector.Outcome
		err := db.QueryRowContext(ctx, query, id).Scan(&outcome)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(err)
		}
		if err == nil && outcome != mcpconnector.Pending {
			if outcome != mcpconnector.Succeeded {
				t.Fatalf("authorization %s recorded %q, want success", id, outcome)
			}
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("authorization %s at %q: %v", id, outcome, ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
}

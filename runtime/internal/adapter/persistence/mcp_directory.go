package persistence

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var directoryIntent = sqljson.New[mcpapp.DirectoryIntent]("intent")

func (m *MCPServerStore) PrepareDirectoryChange(ctx context.Context, pending mcpapp.PendingDirectoryChange, replacement *mcpserver.Server) (mcpapp.PendingDirectoryChange, error) {
	intent := pending.Intent
	if (intent.Change.Replacement == nil) != (replacement == nil) {
		return mcpapp.PendingDirectoryChange{}, errors.New("persistence: MCP directory replacement and launch material must be staged together")
	}
	var material *launchMaterial
	if replacement != nil {
		if intent.Change.Replacement.LaunchGrant != "" || intent.Change.Name != replacement.Name.String() {
			return mcpapp.PendingDirectoryChange{}, errors.New("persistence: MCP launch material differs from its directory change")
		}
		prepared, err := newLaunchMaterial(*replacement)
		if err != nil {
			return mcpapp.PendingDirectoryChange{}, err
		}
		material = &prepared
		intent.Change.Replacement = new(*intent.Change.Replacement)
	}

	err := m.db.independent(ctx, func(ctx context.Context) error {
		db := m.db.connection(ctx)
		var previous bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS (
			SELECT 1 FROM pending_mcp_directory_changes WHERE connector=? AND name=?
		)`, intent.Connector.Installation.String(), intent.Change.Name).Scan(&previous); err != nil {
			return err
		}
		if previous {
			return fmt.Errorf("%w: a directory change for %q is awaiting settlement", operation.ErrInProgress, intent.Change.Name)
		}
		_, claimed, err := m.receipts.Claim(ctx, pending.Receipt, operation.WorkflowSettlement, nil)
		if err != nil {
			return err
		}
		if !claimed {
			return operation.ErrInProgress
		}
		var newGrant string
		if material != nil {
			grant := &intent.Change.Replacement.LaunchGrant
			err := db.QueryRowContext(ctx, `SELECT grant_id FROM mcp_launch_grants
				WHERE connector=? AND server=? AND material=? AND proposal IS NULL`,
				intent.Connector.Installation.String(), intent.Change.Name, grantedLaunch.Of(*material)).Scan(grant)
			if errors.Is(err, sql.ErrNoRows) {
				newGrant = rand.Text()
				*grant = newGrant
			} else if err != nil {
				return err
			}
		}
		if err := intent.Validate(); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO pending_mcp_directory_changes(intent,receipt_key) VALUES(?,?)`, directoryIntent.Of(intent), pending.Receipt.Key); err != nil {
			return err
		}
		if newGrant == "" {
			return nil
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO mcp_servers(name) VALUES(?) ON CONFLICT DO NOTHING`, intent.Change.Name); err != nil {
			return err
		}
		_, err = db.ExecContext(ctx, `INSERT INTO mcp_launch_grants(grant_id,connector,server,material,proposal) VALUES(?,?,?,?,?)`,
			newGrant, intent.Connector.Installation.String(), intent.Change.Name, grantedLaunch.Of(*material), intent.Invocation.ID)
		return err
	})
	if err != nil {
		return mcpapp.PendingDirectoryChange{}, err
	}
	pending.Intent = intent
	return pending, nil
}

func (m *MCPServerStore) PendingDirectoryChange(ctx context.Context, receipt operation.ReplayClaim) (mcpapp.PendingDirectoryChange, bool, error) {
	return scopedPair(ctx, m.db.read, func(ctx context.Context) (mcpapp.PendingDirectoryChange, bool, error) {
		pending := mcpapp.PendingDirectoryChange{Receipt: receipt}
		err := m.db.connection(ctx).QueryRowContext(ctx, `SELECT pending.intent
			FROM pending_mcp_directory_changes pending
			JOIN idempotency_records receipt ON receipt.key=pending.receipt_key
			WHERE receipt.key=? AND receipt.fingerprint=? AND receipt.kind=?`,
			receipt.Key, receipt.Fingerprint, idempotencyPendingResponse).Scan(directoryIntent.Into(&pending.Intent))
		if errors.Is(err, sql.ErrNoRows) {
			return mcpapp.PendingDirectoryChange{}, false, nil
		}
		if err != nil {
			return mcpapp.PendingDirectoryChange{}, false, err
		}
		err = pending.Intent.Validate()
		return pending, err == nil, err
	})
}

func (m *MCPServerStore) PendingDirectoryChanges(ctx context.Context) ([]mcpapp.PendingDirectoryChange, error) {
	return scopedValue(ctx, m.db.read, func(ctx context.Context) ([]mcpapp.PendingDirectoryChange, error) {
		rows, err := m.db.connection(ctx).QueryContext(ctx, `SELECT pending.intent,
			pending.receipt_key, receipt.fingerprint
			FROM pending_mcp_directory_changes pending
			LEFT JOIN idempotency_records receipt ON receipt.key=pending.receipt_key AND receipt.kind=?
			ORDER BY pending.rowid`, idempotencyPendingResponse)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var changes []mcpapp.PendingDirectoryChange
		for rows.Next() {
			var change mcpapp.PendingDirectoryChange
			if err := rows.Scan(directoryIntent.Into(&change.Intent), &change.Receipt.Key, &change.Receipt.Fingerprint); err != nil {
				return nil, err
			}
			if err := change.Intent.Validate(); err != nil {
				return nil, err
			}
			changes = append(changes, change)
		}
		return changes, rows.Err()
	})
}

func (m *MCPServerStore) CompleteDirectoryChange(ctx context.Context, pending mcpapp.PendingDirectoryChange, accepted bool, payload []byte) error {
	return m.db.independent(ctx, func(ctx context.Context) error {
		if err := m.settleLaunchGrants(ctx, pending.Intent, accepted); err != nil {
			return err
		}
		result, err := m.db.connection(ctx).ExecContext(ctx, `DELETE FROM pending_mcp_directory_changes WHERE invocation=? AND receipt_key=?`, pending.Intent.Invocation.ID, pending.Receipt.Key)
		if err != nil {
			return err
		}
		deleted, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if deleted != 1 {
			return operation.ErrClaimLost
		}
		_, err = m.receipts.Complete(ctx, operation.ReplayRecord{
			Key: pending.Receipt.Key, Fingerprint: pending.Receipt.Fingerprint, Payload: payload,
		})
		return err
	})
}

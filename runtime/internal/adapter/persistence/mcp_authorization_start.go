package persistence

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
)

func (m *MCPServerStore) PrepareAuthorizationStart(ctx context.Context, pending mcpapp.PendingAuthorizationStart) error {
	if err := pending.Intent.Validate(); err != nil {
		return err
	}
	intent, err := json.Marshal(pending.Intent, json.Deterministic(true))
	if err != nil {
		return err
	}
	return m.db.independent(ctx, func(tx context.Context) error {
		db := m.db.connection(tx)
		var existing bool
		if err := db.QueryRowContext(tx, `SELECT EXISTS(SELECT 1 FROM pending_mcp_authorization_starts WHERE connector=? AND epoch=? AND name=?)`,
			pending.Intent.Connector.Installation.String(), pending.Intent.Start.Epoch, pending.Intent.Start.Name).Scan(&existing); err != nil {
			return err
		}
		if existing {
			return operation.ErrInProgress
		}
		_, claimed, err := m.receipts.Claim(tx, pending.Receipt, operation.WorkflowSettlement, nil)
		if err != nil {
			return err
		}
		if !claimed {
			return operation.ErrInProgress
		}
		_, err = db.ExecContext(tx, `INSERT INTO pending_mcp_authorization_starts(intent,receipt_key) VALUES(?,?)`, string(intent), pending.Receipt.Key)
		return err
	})
}

func (m *MCPServerStore) PendingAuthorizationStart(ctx context.Context, receipt operation.ReplayClaim) (mcpapp.PendingAuthorizationStart, bool, error) {
	return scopedPair(ctx, m.db.read, func(tx context.Context) (mcpapp.PendingAuthorizationStart, bool, error) {
		var data string
		err := m.db.connection(tx).QueryRowContext(tx, `SELECT start.intent
			FROM pending_mcp_authorization_starts start JOIN idempotency_records receipt ON receipt.key=start.receipt_key
			WHERE receipt.key=? AND receipt.fingerprint=? AND receipt.kind=?`, receipt.Key, receipt.Fingerprint, idempotencyPendingResponse).Scan(&data)
		if errors.Is(err, sql.ErrNoRows) {
			return mcpapp.PendingAuthorizationStart{}, false, nil
		}
		if err != nil {
			return mcpapp.PendingAuthorizationStart{}, false, err
		}
		pending, err := decodeAuthorizationStart(data, receipt)
		return pending, err == nil, err
	})
}

func (m *MCPServerStore) PendingAuthorizationStarts(ctx context.Context) ([]mcpapp.PendingAuthorizationStart, error) {
	return scopedValue(ctx, m.db.read, func(tx context.Context) ([]mcpapp.PendingAuthorizationStart, error) {
		rows, err := m.db.connection(tx).QueryContext(tx, `SELECT start.intent, start.receipt_key, receipt.fingerprint
			FROM pending_mcp_authorization_starts start LEFT JOIN idempotency_records receipt ON receipt.key=start.receipt_key AND receipt.kind=?
			ORDER BY start.rowid`, idempotencyPendingResponse)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var starts []mcpapp.PendingAuthorizationStart
		for rows.Next() {
			var data string
			var receipt operation.ReplayClaim
			if err := rows.Scan(&data, &receipt.Key, &receipt.Fingerprint); err != nil {
				return nil, err
			}
			start, err := decodeAuthorizationStart(data, receipt)
			if err != nil {
				return nil, err
			}
			starts = append(starts, start)
		}
		return starts, rows.Err()
	})
}

func decodeAuthorizationStart(data string, receipt operation.ReplayClaim) (mcpapp.PendingAuthorizationStart, error) {
	var intent mcpapp.AuthorizationIntent
	if err := json.Unmarshal([]byte(data), &intent, json.RejectUnknownMembers(true)); err != nil {
		return mcpapp.PendingAuthorizationStart{}, err
	}
	return mcpapp.PendingAuthorizationStart{Intent: intent, Receipt: receipt}, intent.Validate()
}

func (m *MCPServerStore) CompleteAuthorizationStart(ctx context.Context, pending mcpapp.PendingAuthorizationStart, accepted bool, payload []byte) error {
	return m.db.independent(ctx, func(tx context.Context) error {
		result, err := m.db.connection(tx).ExecContext(tx, `DELETE FROM pending_mcp_authorization_starts WHERE invocation=? AND receipt_key=?`, pending.Intent.Invocation.ID, pending.Receipt.Key)
		if err != nil {
			return err
		}
		removed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if removed != 1 {
			return operation.ErrClaimLost
		}
		if accepted {
			connector, err := encodeStoredJSON(pending.Intent.Connector)
			if err != nil {
				return err
			}
			start := pending.Intent.Start
			_, err = m.db.connection(tx).ExecContext(tx, `INSERT INTO mcp_authorization_routes(attempt,connector,name,epoch) VALUES (?,?,?,?)`,
				start.AttemptID, string(connector), start.Name, start.Epoch)
			if err != nil {
				return err
			}
		}
		_, err = m.receipts.Complete(tx, operation.ReplayRecord{Key: pending.Receipt.Key, Fingerprint: pending.Receipt.Fingerprint, Payload: payload})
		return err
	})
}

func (m *MCPServerStore) AuthorizationRoute(ctx context.Context, id mcpapp.AuthorizationAttemptID) (mcpapp.AuthorizationRoute, bool, error) {
	return scopedPair(ctx, m.db.read, func(tx context.Context) (mcpapp.AuthorizationRoute, bool, error) {
		var connector, name, epoch string
		err := m.db.connection(tx).QueryRowContext(tx, `SELECT connector,name,epoch FROM mcp_authorization_routes WHERE attempt=?`, id.String()).Scan(&connector, &name, &epoch)
		if errors.Is(err, sql.ErrNoRows) {
			return mcpapp.AuthorizationRoute{}, false, nil
		}
		if err != nil {
			return mcpapp.AuthorizationRoute{}, false, err
		}
		route, err := decodeAuthorizationRoute(connector, name, epoch)
		return route, err == nil, err
	})
}

func decodeAuthorizationRoute(connector, name, epoch string) (mcpapp.AuthorizationRoute, error) {
	route := mcpapp.AuthorizationRoute{Epoch: epoch}
	if err := decodeStoredJSON([]byte(connector), &route.Connector); err != nil {
		return mcpapp.AuthorizationRoute{}, err
	}
	var err error
	route.Name, err = mcpserver.ParseServerName(name)
	return route, err
}

func (m *MCPServerStore) AuthorizationConnectors(ctx context.Context) ([]plugin.BindingChoice, error) {
	return scopedValue(ctx, m.db.read, func(tx context.Context) ([]plugin.BindingChoice, error) {
		rows, err := m.db.connection(tx).QueryContext(tx, `SELECT DISTINCT connector FROM mcp_authorization_routes ORDER BY connector`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var connectors []plugin.BindingChoice
		for rows.Next() {
			var encoded []byte
			if err := rows.Scan(&encoded); err != nil {
				return nil, err
			}
			var connector plugin.BindingChoice
			if err := decodeStoredJSON(encoded, &connector); err != nil {
				return nil, err
			}
			connectors = append(connectors, connector)
		}
		return connectors, rows.Err()
	})
}

func (m *MCPServerStore) LatestAuthorizations(ctx context.Context, connector plugin.BindingChoice, epoch string) (map[mcpserver.ServerName]mcpapp.AuthorizationAttemptID, error) {
	encoded, err := encodeStoredJSON(connector)
	if err != nil {
		return nil, err
	}
	return scopedValue(ctx, m.db.read, func(tx context.Context) (map[mcpserver.ServerName]mcpapp.AuthorizationAttemptID, error) {
		rows, err := m.db.connection(tx).QueryContext(tx, `SELECT name,attempt FROM mcp_authorization_routes WHERE rowid IN (
 SELECT max(rowid) FROM mcp_authorization_routes WHERE connector=? AND epoch=? GROUP BY name)`, string(encoded), epoch)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		latest := make(map[mcpserver.ServerName]mcpapp.AuthorizationAttemptID)
		for rows.Next() {
			var name, text string
			if err := rows.Scan(&name, &text); err != nil {
				return nil, err
			}
			key, err := mcpserver.ParseServerName(name)
			if err != nil {
				return nil, err
			}
			id, err := mcpapp.ParseAuthorizationAttemptID(text)
			if err != nil {
				return nil, err
			}
			latest[key] = id
		}
		return latest, rows.Err()
	})
}

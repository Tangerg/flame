package persistence

import (
	"context"
	"database/sql"
	"errors"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var (
	authorizationIntent  = sqljson.New[mcpapp.AuthorizationIntent]("intent")
	authorizingConnector = sqljson.New[plugin.BindingChoice]("connector")
)

func (m *MCPServerStore) PrepareAuthorizationStart(ctx context.Context, pending mcpapp.PendingAuthorizationStart) error {
	if err := pending.Intent.Validate(); err != nil {
		return err
	}
	return m.db.independent(ctx, func(ctx context.Context) error {
		db := m.db.connection(ctx)
		var existing bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pending_mcp_authorization_starts WHERE connector=? AND epoch=? AND name=?)`,
			pending.Intent.Connector.Installation.String(), pending.Intent.Start.Epoch, pending.Intent.Start.Name).Scan(&existing); err != nil {
			return err
		}
		if existing {
			return operation.ErrInProgress
		}
		_, claimed, err := m.receipts.Claim(ctx, pending.Receipt, operation.WorkflowSettlement, nil)
		if err != nil {
			return err
		}
		if !claimed {
			return operation.ErrInProgress
		}
		_, err = db.ExecContext(ctx, `INSERT INTO pending_mcp_authorization_starts(intent,receipt_key) VALUES(?,?)`, authorizationIntent.Of(pending.Intent), pending.Receipt.Key)
		return err
	})
}

func (m *MCPServerStore) PendingAuthorizationStart(ctx context.Context, receipt operation.ReplayClaim) (mcpapp.PendingAuthorizationStart, bool, error) {
	return scopedPair(ctx, m.db.read, func(ctx context.Context) (mcpapp.PendingAuthorizationStart, bool, error) {
		pending := mcpapp.PendingAuthorizationStart{Receipt: receipt}
		err := m.db.connection(ctx).QueryRowContext(ctx, `SELECT start.intent
			FROM pending_mcp_authorization_starts start JOIN idempotency_records receipt ON receipt.key=start.receipt_key
			WHERE receipt.key=? AND receipt.fingerprint=? AND receipt.kind=?`, receipt.Key, receipt.Fingerprint, idempotencyPendingResponse).
			Scan(authorizationIntent.Into(&pending.Intent))
		if errors.Is(err, sql.ErrNoRows) {
			return mcpapp.PendingAuthorizationStart{}, false, nil
		}
		if err != nil {
			return mcpapp.PendingAuthorizationStart{}, false, err
		}
		err = pending.Intent.Validate()
		return pending, err == nil, err
	})
}

func (m *MCPServerStore) PendingAuthorizationStarts(ctx context.Context) ([]mcpapp.PendingAuthorizationStart, error) {
	return scopedValue(ctx, m.db.read, func(ctx context.Context) ([]mcpapp.PendingAuthorizationStart, error) {
		rows, err := m.db.connection(ctx).QueryContext(ctx, `SELECT start.intent, start.receipt_key, receipt.fingerprint
			FROM pending_mcp_authorization_starts start LEFT JOIN idempotency_records receipt ON receipt.key=start.receipt_key AND receipt.kind=?
			ORDER BY start.rowid`, idempotencyPendingResponse)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var starts []mcpapp.PendingAuthorizationStart
		for rows.Next() {
			var start mcpapp.PendingAuthorizationStart
			if err := rows.Scan(authorizationIntent.Into(&start.Intent), &start.Receipt.Key, &start.Receipt.Fingerprint); err != nil {
				return nil, err
			}
			if err := start.Intent.Validate(); err != nil {
				return nil, err
			}
			starts = append(starts, start)
		}
		return starts, rows.Err()
	})
}

func (m *MCPServerStore) CompleteAuthorizationStart(ctx context.Context, pending mcpapp.PendingAuthorizationStart, accepted bool, payload []byte) error {
	return m.db.independent(ctx, func(ctx context.Context) error {
		result, err := m.db.connection(ctx).ExecContext(ctx, `DELETE FROM pending_mcp_authorization_starts WHERE invocation=? AND receipt_key=?`, pending.Intent.Invocation.ID, pending.Receipt.Key)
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
			start := pending.Intent.Start
			if _, err := m.db.connection(ctx).ExecContext(ctx, `INSERT INTO mcp_authorization_routes(attempt,connector,name,epoch) VALUES (?,?,?,?)`,
				start.AttemptID, authorizingConnector.Of(pending.Intent.Connector), start.Name, start.Epoch); err != nil {
				return err
			}
		}
		_, err = m.receipts.Complete(ctx, operation.ReplayRecord{Key: pending.Receipt.Key, Fingerprint: pending.Receipt.Fingerprint, Payload: payload})
		return err
	})
}

func (m *MCPServerStore) AuthorizationRoute(ctx context.Context, id mcpapp.AuthorizationAttemptID) (mcpapp.AuthorizationRoute, bool, error) {
	return scopedPair(ctx, m.db.read, func(ctx context.Context) (mcpapp.AuthorizationRoute, bool, error) {
		var route mcpapp.AuthorizationRoute
		var name string
		err := m.db.connection(ctx).QueryRowContext(ctx, `SELECT connector,name,epoch FROM mcp_authorization_routes WHERE attempt=?`, id.String()).
			Scan(authorizingConnector.Into(&route.Connector), &name, &route.Epoch)
		if errors.Is(err, sql.ErrNoRows) {
			return mcpapp.AuthorizationRoute{}, false, nil
		}
		if err != nil {
			return mcpapp.AuthorizationRoute{}, false, err
		}
		route.Name, err = mcpserver.ParseName(name)
		return route, err == nil, err
	})
}

func (m *MCPServerStore) AuthorizationConnectors(ctx context.Context) ([]plugin.BindingChoice, error) {
	return scopedValue(ctx, m.db.read, func(ctx context.Context) ([]plugin.BindingChoice, error) {
		rows, err := m.db.connection(ctx).QueryContext(ctx, `SELECT DISTINCT connector FROM mcp_authorization_routes ORDER BY connector`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var connectors []plugin.BindingChoice
		for rows.Next() {
			var connector plugin.BindingChoice
			if err := rows.Scan(authorizingConnector.Into(&connector)); err != nil {
				return nil, err
			}
			connectors = append(connectors, connector)
		}
		return connectors, rows.Err()
	})
}

func (m *MCPServerStore) LatestAuthorizations(ctx context.Context, connector plugin.BindingChoice, epoch string, only *mcpserver.Name) (map[mcpserver.Name]mcpapp.AuthorizationAttemptID, error) {
	return scopedValue(ctx, m.db.read, func(ctx context.Context) (map[mcpserver.Name]mcpapp.AuthorizationAttemptID, error) {
		var nameFilter *string
		if only != nil {
			nameFilter = new(only.String())
		}
		rows, err := m.db.connection(ctx).QueryContext(ctx, `SELECT name,attempt FROM mcp_authorization_routes WHERE rowid IN (
 SELECT max(rowid) FROM mcp_authorization_routes WHERE connector=?1 AND epoch=?2 AND (?3 IS NULL OR name=?3) GROUP BY name)`, authorizingConnector.Of(connector), epoch, nameFilter)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		latest := make(map[mcpserver.Name]mcpapp.AuthorizationAttemptID)
		for rows.Next() {
			var name, text string
			if err := rows.Scan(&name, &text); err != nil {
				return nil, err
			}
			key, err := mcpserver.ParseName(name)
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

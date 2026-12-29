package persistence

import (
	"context"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
)

func (m *MCPServerStore) RecordAuthorizationFinish(ctx context.Context, finish mcpapp.AuthorizationFinish) error {
	return m.db.independent(ctx, func(ctx context.Context) error {
		_, err := m.db.connection(ctx).ExecContext(ctx, `INSERT INTO pending_mcp_authorization_finishes(attempt,outcome,invocation) VALUES(?,?,?)`,
			finish.ID.String(), finish.Outcome, storedInvocation.Of(finish.Invocation))
		return err
	})
}

func (m *MCPServerStore) PendingAuthorizationFinishes(ctx context.Context) ([]mcpapp.PendingAuthorizationFinish, error) {
	return scopedValue(ctx, m.db.read, func(ctx context.Context) ([]mcpapp.PendingAuthorizationFinish, error) {
		rows, err := m.db.connection(ctx).QueryContext(ctx, `SELECT f.attempt,f.outcome,f.invocation,r.connector,r.name,r.epoch
			FROM pending_mcp_authorization_finishes f JOIN mcp_authorization_routes r ON f.attempt=r.attempt
			ORDER BY f.rowid`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var finishes []mcpapp.PendingAuthorizationFinish
		for rows.Next() {
			var id, name string
			var pending mcpapp.PendingAuthorizationFinish
			if err := rows.Scan(&id, &pending.Outcome, storedInvocation.Into(&pending.Invocation),
				authorizingConnector.Into(&pending.Route.Connector), &name, &pending.Route.Epoch); err != nil {
				return nil, err
			}
			pending.ID, err = mcpapp.ParseAuthorizationAttemptID(id)
			if err != nil {
				return nil, err
			}
			pending.Route.Name, err = mcpserver.ParseName(name)
			if err != nil {
				return nil, err
			}
			finishes = append(finishes, pending)
		}
		return finishes, rows.Err()
	})
}

func (m *MCPServerStore) CompleteAuthorizationFinish(ctx context.Context, id mcpapp.AuthorizationAttemptID) error {
	return m.db.independent(ctx, func(ctx context.Context) error {
		result, err := m.db.connection(ctx).ExecContext(ctx, `DELETE FROM pending_mcp_authorization_finishes WHERE attempt=?`, id.String())
		if err != nil {
			return err
		}
		removed, err := result.RowsAffected()
		if err == nil && removed != 1 {
			err = operation.ErrClaimLost
		}
		return err
	})
}

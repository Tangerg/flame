package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
)

type mcpAuthorizationStore struct{ db *database }

func newMCPAuthorizationStore(db *database) *mcpAuthorizationStore {
	return &mcpAuthorizationStore{db: db}
}

func (m *mcpAuthorizationStore) BeginOAuthExchange(ctx context.Context, target mcpserver.OAuthTarget) (string, error) {
	return scopedValue(ctx, m.db.independent, func(ctx context.Context) (string, error) {
		var claim string
		args := append([]any{target.Fingerprint().String()}, mcpSourceArgs(target.ID())...)
		err := m.db.connection(ctx).QueryRowContext(ctx, `INSERT INTO mcp_oauth_exchange_claims(source_id, target_fingerprint, claim)
		 SELECT id, ?, lower(hex(randomblob(16))) FROM mcp_sources WHERE origin = ? AND installation_id IS ? AND name = ?
		 ON CONFLICT(source_id) DO UPDATE SET
		   target_fingerprint = excluded.target_fingerprint, claim = excluded.claim
		 RETURNING claim`, args...).Scan(&claim)
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("sqlite: begin mcp oauth exchange for %s: %w", target.ID(), mcpserver.ErrOAuthSessionSuperseded)
		}
		if err != nil {
			return "", fmt.Errorf("sqlite: begin mcp oauth exchange: %w", err)
		}
		return claim, nil
	})
}

func (m *mcpAuthorizationStore) CommitOAuthGrant(ctx context.Context, server mcpserver.ID, claim string, payload []byte) (string, error) {
	return scopedValue(ctx, m.db.independent, func(ctx context.Context) (string, error) {
		var binding string
		args := append(append([]any{payload}, mcpSourceArgs(server)...), claim)
		err := m.db.connection(ctx).QueryRowContext(ctx, `INSERT INTO mcp_oauth_sessions(source_id, target_fingerprint, binding, payload)
		 SELECT source_id, target_fingerprint, lower(hex(randomblob(16))), ?
		 FROM mcp_oauth_exchange_claims WHERE source_id = `+mcpSourceIDQuery+` AND claim = ?
		 ON CONFLICT(source_id) DO UPDATE SET
		 target_fingerprint = excluded.target_fingerprint, binding = excluded.binding, payload = excluded.payload
		 RETURNING binding`, args...).Scan(&binding)
		if errors.Is(err, sql.ErrNoRows) {
			return "", mcpserver.ErrOAuthSessionSuperseded
		}
		if err != nil {
			return "", fmt.Errorf("sqlite: commit mcp oauth grant: %w", err)
		}
		if _, err := m.db.connection(ctx).ExecContext(ctx,
			`DELETE FROM mcp_oauth_exchange_claims WHERE source_id = `+mcpSourceIDQuery+` AND claim = ?`,
			append(mcpSourceArgs(server), claim)...); err != nil {
			return "", fmt.Errorf("sqlite: consume mcp oauth exchange: %w", err)
		}
		return binding, nil
	})
}

func (m *mcpAuthorizationStore) LoadOAuthSession(ctx context.Context, target mcpserver.OAuthTarget) ([]byte, string, bool, error) {
	return scopedTriple(ctx, m.db.read, func(ctx context.Context) ([]byte, string, bool, error) {
		var payload []byte
		var binding string
		args := append(mcpSourceArgs(target.ID()), target.Fingerprint().String())
		err := m.db.connection(ctx).QueryRowContext(ctx, `SELECT payload, binding FROM mcp_oauth_sessions
		 WHERE source_id = `+mcpSourceIDQuery+` AND target_fingerprint = ?`, args...).Scan(&payload, &binding)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", false, nil
		}
		if err != nil {
			return nil, "", false, fmt.Errorf("sqlite: load mcp oauth session: %w", err)
		}
		return payload, binding, true, nil
	})
}

func (m *mcpAuthorizationStore) RefreshOAuthSession(ctx context.Context, server mcpserver.ID, binding string, payload []byte) error {
	return m.db.write(ctx, func(ctx context.Context) error {
		result, err := m.db.connection(ctx).ExecContext(ctx, `UPDATE mcp_oauth_sessions SET payload = ? WHERE source_id = `+mcpSourceIDQuery+` AND binding = ?`, append(append([]any{payload}, mcpSourceArgs(server)...), binding)...)
		if err != nil {
			return fmt.Errorf("sqlite: refresh mcp oauth grant: %w", err)
		}
		return oauthGrantApplied(result)
	})
}

func (m *mcpAuthorizationStore) RemoveOAuthSession(ctx context.Context, server mcpserver.ID, binding string) error {
	return m.db.write(ctx, func(ctx context.Context) error {
		result, err := m.db.connection(ctx).ExecContext(ctx, `DELETE FROM mcp_oauth_sessions WHERE source_id = `+mcpSourceIDQuery+` AND binding = ?`, append(mcpSourceArgs(server), binding)...)
		if err != nil {
			return fmt.Errorf("sqlite: remove mcp oauth session: %w", err)
		}
		return oauthGrantApplied(result)
	})
}

func oauthGrantApplied(result sql.Result) error {
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("sqlite: inspect mcp oauth grant: %w", err)
	}
	if changed != 1 {
		return mcpserver.ErrOAuthSessionSuperseded
	}
	return nil
}

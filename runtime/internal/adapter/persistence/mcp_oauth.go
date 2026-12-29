package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var oauthSession = sqljson.New[mcpserver.OAuthSession]("session")

type mcpAuthorizationStore struct{ db *database }

func newMCPAuthorizationStore(db *database) *mcpAuthorizationStore {
	return &mcpAuthorizationStore{db: db}
}

func (m *mcpAuthorizationStore) BeginOAuthExchange(ctx context.Context, target mcpserver.OAuthTarget) (string, error) {
	return scopedValue(ctx, m.db.independent, func(ctx context.Context) (string, error) {
		var claim string
		err := m.db.connection(ctx).QueryRowContext(ctx, `INSERT INTO mcp_oauth_exchange_claims(server, target_fingerprint, claim)
		 SELECT name, ?, lower(hex(randomblob(16))) FROM mcp_servers WHERE name = ?
		 ON CONFLICT(server) DO UPDATE SET
		   target_fingerprint = excluded.target_fingerprint, claim = excluded.claim
		 RETURNING claim`, target.Fingerprint(), target.Name.String()).Scan(&claim)
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("persistence: begin mcp oauth exchange for %s: %w", target.Name, mcpserver.ErrOAuthSessionSuperseded)
		}
		if err != nil {
			return "", fmt.Errorf("persistence: begin mcp oauth exchange: %w", err)
		}
		return claim, nil
	})
}

func (m *mcpAuthorizationStore) CommitOAuthGrant(ctx context.Context, server mcpserver.Name, claim string, session mcpserver.OAuthSession) (string, error) {
	if err := session.Validate(); err != nil {
		return "", err
	}
	return scopedValue(ctx, m.db.independent, func(ctx context.Context) (string, error) {
		var binding string
		err := m.db.connection(ctx).QueryRowContext(ctx, `INSERT INTO mcp_oauth_sessions(server, target_fingerprint, binding, session)
		 SELECT server, target_fingerprint, lower(hex(randomblob(16))), ?
		 FROM mcp_oauth_exchange_claims WHERE server = ? AND claim = ?
		 ON CONFLICT(server) DO UPDATE SET
		 target_fingerprint = excluded.target_fingerprint, binding = excluded.binding, session = excluded.session
		 RETURNING binding`, oauthSession.Of(session), server.String(), claim).Scan(&binding)
		if errors.Is(err, sql.ErrNoRows) {
			return "", mcpserver.ErrOAuthSessionSuperseded
		}
		if err != nil {
			return "", fmt.Errorf("persistence: commit mcp oauth grant: %w", err)
		}
		if _, err := m.db.connection(ctx).ExecContext(ctx, `DELETE FROM mcp_oauth_exchange_claims WHERE server = ? AND claim = ?`, server.String(), claim); err != nil {
			return "", fmt.Errorf("persistence: consume mcp oauth exchange: %w", err)
		}
		return binding, nil
	})
}

func (m *mcpAuthorizationStore) LoadOAuthSession(ctx context.Context, target mcpserver.OAuthTarget) (mcpserver.OAuthSession, string, bool, error) {
	return scopedTriple(ctx, m.db.read, func(ctx context.Context) (mcpserver.OAuthSession, string, bool, error) {
		var session mcpserver.OAuthSession
		var binding string
		err := m.db.connection(ctx).QueryRowContext(ctx, `SELECT session, binding FROM mcp_oauth_sessions
		 WHERE server = ? AND target_fingerprint = ?`, target.Name.String(), target.Fingerprint()).Scan(oauthSession.Into(&session), &binding)
		if errors.Is(err, sql.ErrNoRows) {
			return mcpserver.OAuthSession{}, "", false, nil
		}
		if err == nil {
			err = session.Validate()
		}
		if err != nil {
			return mcpserver.OAuthSession{}, "", false, fmt.Errorf("persistence: load mcp oauth session: %w", err)
		}
		return session, binding, true, nil
	})
}

func (m *mcpAuthorizationStore) RefreshOAuthSession(ctx context.Context, server mcpserver.Name, binding string, session mcpserver.OAuthSession) error {
	if err := session.Validate(); err != nil {
		return err
	}
	return m.db.write(ctx, func(ctx context.Context) error {
		result, err := m.db.connection(ctx).ExecContext(ctx, `UPDATE mcp_oauth_sessions SET session = ? WHERE server = ? AND binding = ?`, oauthSession.Of(session), server.String(), binding)
		if err != nil {
			return fmt.Errorf("persistence: refresh mcp oauth grant: %w", err)
		}
		return oauthGrantApplied(result)
	})
}

func (m *mcpAuthorizationStore) RemoveOAuthSession(ctx context.Context, server mcpserver.Name, binding string) error {
	return m.db.write(ctx, func(ctx context.Context) error {
		result, err := m.db.connection(ctx).ExecContext(ctx, `DELETE FROM mcp_oauth_sessions WHERE server = ? AND binding = ?`, server.String(), binding)
		if err != nil {
			return fmt.Errorf("persistence: remove mcp oauth session: %w", err)
		}
		return oauthGrantApplied(result)
	})
}

func oauthGrantApplied(result sql.Result) error {
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("persistence: inspect mcp oauth grant: %w", err)
	}
	if changed != 1 {
		return mcpserver.ErrOAuthSessionSuperseded
	}
	return nil
}

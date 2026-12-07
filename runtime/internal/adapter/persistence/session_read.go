package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

const sessionCatalogOrder = `favorite DESC, updated_at DESC, id DESC`

// The anchor is the full sort key (pinned, update time, id) because earlier
// components tie freely; a partial bound would drop or repeat rows.
func (s *SessionStore) ListPage(ctx context.Context, read session.CatalogRead) ([]sessions.CatalogEntry, error) {
	if err := read.Validate(); err != nil {
		return nil, fmt.Errorf("sqlite: list sessions: %w", err)
	}
	filter := read.Filter()
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]sessions.CatalogEntry, error) {
		query := `SELECT ` + sessionColumns + ` FROM sessions`
		var predicates []string
		var args []any
		if search, present := filter.Search(); present {
			predicates = append(predicates, `(instr(title_search, ?) > 0 OR instr(workspace_search, ?) > 0)`)
			args = append(args, search, search)
		}
		if prefix, present := filter.IDPrefix(); present {
			predicate, err := s.catalogPrefix(ctx, prefix, read.Limit())
			if err != nil {
				return nil, err
			}
			predicates = append(predicates, predicate)
			args = append(args, prefix, prefix)
		}
		if workspacePath, present := filter.WorkspacePath(); present {
			predicates = append(predicates, `workspace_path = ?`)
			args = append(args, workspacePath)
		}
		if project, present := filter.Project(); present {
			predicates = append(predicates, `project_id = ?`)
			args = append(args, project.String())
		}
		if after, present := read.After(); present {
			predicates = append(predicates, `(favorite, updated_at, id) < (?, ?, ?)`)
			args = append(args, boolToInt(after.Favorite()), after.UpdatedAt().UnixNano(), after.ID())
		}
		if len(predicates) > 0 {
			query += ` WHERE ` + strings.Join(predicates, ` AND `)
		}
		query += ` ORDER BY ` + sessionCatalogOrder + ` LIMIT ?`
		args = append(args, read.Limit())
		rows, err := s.db.connection(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("sqlite: list sessions: %w", err)
		}
		defer rows.Close()
		out := make([]sessions.CatalogEntry, 0)
		for rows.Next() {
			sess, err := rowToSession(rows)
			if err != nil {
				return nil, err
			}
			out = append(out, sessions.CatalogEntry{Session: sess})
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: list sessions: %w", err)
		}
		if err := s.readRunOverviews(ctx, out); err != nil {
			return nil, err
		}
		return out, nil
	})
}

func (s *SessionStore) catalogPrefix(ctx context.Context, prefix string, limit int) (string, error) {
	// No valid UTF-8 suffix reaches 0xff under the ID's binary collation.
	const bounds = ` BETWEEN ? AND (? || X'ff')`
	var spansPages bool
	err := s.db.connection(ctx).QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM sessions WHERE id`+bounds+` LIMIT 1 OFFSET ?)`,
		prefix, prefix, limit).Scan(&spansPages)
	if err != nil {
		return "", fmt.Errorf("sqlite: seek Session identity prefix: %w", err)
	}
	if spansPages {
		// Unary + keeps SQLite on the ordered catalog index, so a common prefix
		// can stop at the page boundary instead of sorting every matching ID.
		return "+id" + bounds, nil
	}
	return "id" + bounds, nil
}

func (s *SessionStore) WorkspaceUsage(ctx context.Context) ([]workspace.SessionUsage, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]workspace.SessionUsage, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT workspace_path, COUNT(*), MAX(updated_at) AS last_active_at
			FROM sessions GROUP BY workspace_path ORDER BY last_active_at DESC, workspace_path`)
		if err != nil {
			return nil, fmt.Errorf("sqlite: read workspace Session usage: %w", err)
		}
		defer rows.Close()
		var usage []workspace.SessionUsage
		for rows.Next() {
			var value workspace.SessionUsage
			var path string
			var updatedAt int64
			if err := rows.Scan(&path, &value.SessionCount, &updatedAt); err != nil {
				return nil, fmt.Errorf("sqlite: read workspace Session usage: %w", err)
			}
			value.Workspace, err = session.NewWorkspace(path)
			if err != nil {
				return nil, fmt.Errorf("sqlite: read workspace Session usage: %w", err)
			}
			value.LastActiveAt = time.Unix(0, updatedAt).UTC()
			usage = append(usage, value)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: read workspace Session usage: %w", err)
		}
		return usage, nil
	})
}

func (s *SessionStore) Exists(ctx context.Context, id identity.SessionID) (bool, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (bool, error) {
		if err := validateResource("check Session existence", id); err != nil {
			return false, err
		}
		var exists bool
		if err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id = ?)`, id).Scan(&exists); err != nil {
			return false, fmt.Errorf("sqlite: session exists: %w", err)
		}
		return exists, nil
	})
}

func (s *SessionStore) Get(ctx context.Context, id identity.SessionID) (session.Session, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (session.Session, error) {
		if err := validateResource("read Session", id); err != nil {
			return session.Session{}, err
		}
		row := s.db.connection(ctx).QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE id = ?`, id)
		sess, err := rowToSession(row)
		if errors.Is(err, sql.ErrNoRows) {
			return session.Session{}, session.ErrNotFound
		}
		if err != nil {
			return session.Session{}, fmt.Errorf("sqlite: get session: %w", err)
		}
		return sess, nil
	})
}

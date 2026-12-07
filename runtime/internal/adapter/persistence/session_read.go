package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

const sessionCatalogOrder = `favorite DESC, updated_at DESC, id DESC`

func (s *SessionStore) List(ctx context.Context) ([]session.Session, error) {
	return s.list(ctx, session.AllCatalogEntries(), nil, 0)
}

// The anchor is the full sort key (pinned, update time, id) because earlier
// components tie freely; a partial bound would drop or repeat rows.
func (s *SessionStore) ListPage(ctx context.Context, read session.CatalogRead) ([]session.Session, error) {
	if err := read.Validate(); err != nil {
		return nil, fmt.Errorf("sqlite: list sessions: %w", err)
	}
	var after *session.CatalogAnchor
	if value, present := read.After(); present {
		after = &value
	}
	return s.list(ctx, read.Filter(), after, read.Limit())
}

func (s *SessionStore) list(ctx context.Context, filter session.CatalogFilter, after *session.CatalogAnchor, limit int) ([]session.Session, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]session.Session, error) {
		query := `SELECT ` + sessionColumns + ` FROM sessions`
		var predicates []string
		var args []any
		if search, present := filter.Search(); present {
			predicates = append(predicates, `(instr(title_search, ?) > 0 OR instr(workspace_search, ?) > 0)`)
			args = append(args, search, search)
		}
		if prefix, present := filter.IDPrefix(); present {
			predicates = append(predicates, `instr(id, ?) = 1`)
			args = append(args, prefix)
		}
		if workspacePath, present := filter.WorkspacePath(); present {
			predicates = append(predicates, `workspace_path = ?`)
			args = append(args, workspacePath)
		}
		if project, present := filter.Project(); present {
			predicates = append(predicates, `project_id = ?`)
			args = append(args, project.String())
		}
		if after != nil {
			predicates = append(predicates, `(favorite, updated_at, id) < (?, ?, ?)`)
			args = append(args, boolToInt(after.Favorite()), after.UpdatedAt().UnixNano(), after.ID())
		}
		if len(predicates) > 0 {
			query += ` WHERE ` + strings.Join(predicates, ` AND `)
		}
		query += ` ORDER BY ` + sessionCatalogOrder
		if limit > 0 {
			query += ` LIMIT ?`
			args = append(args, limit)
		}
		rows, err := s.db.connection(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("sqlite: list sessions: %w", err)
		}
		defer rows.Close()
		out := make([]session.Session, 0)
		for rows.Next() {
			sess, err := rowToSession(rows)
			if err != nil {
				return nil, err
			}
			out = append(out, sess)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: list sessions: %w", err)
		}
		return out, nil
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

package persistence

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// The inherited prefix belongs to another Session, even when its clock was ahead.
const sessionActivity = `(
 SELECT sessions.*,
    MAX(created_at, COALESCE((SELECT MAX(updated_at) FROM runs WHERE session_id = sessions.id AND seq > sessions.inherited_through), created_at),
        COALESCE((SELECT MAX(started_at) FROM visible_model_calls WHERE session_id = sessions.id AND run_id IS NOT NULL), created_at)) AS last_activity_at
 FROM sessions
)`

func (s *SessionStore) Workspace(ctx context.Context, id string) (session.Workspace, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (session.Workspace, error) {
		var path string
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT path FROM workspace_roots WHERE id=?`, id).Scan(&path)
		if errors.Is(err, sql.ErrNoRows) {
			return session.Workspace{}, workspace.ErrPathOutsideRoot
		}
		if err != nil {
			return session.Workspace{}, fmt.Errorf("persistence: read workspace: %w", err)
		}
		return session.NewWorkspace(id, path)
	})
}

func (s *SessionStore) WorkspaceUsage(ctx context.Context, q workspace.CatalogRead) ([]workspace.SessionUsage, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]workspace.SessionUsage, error) {
		roots := ""
		if q.Roots != nil {
			addresses := make(map[string]string, len(q.Roots))
			for _, root := range q.Roots {
				addresses[root.ID()] = root.Path()
			}
			data, err := json.Marshal(addresses)
			if err != nil {
				return nil, err
			}
			roots = string(data)
		}
		// Keep unbound addresses available for exact lookups. The default catalog
		// represents the workspaces in use, never the history of chooser visits.
		rows, err := s.db.connection(ctx).QueryContext(ctx, `WITH usage AS (
            SELECT workspace_id,COUNT(*) AS count, MAX(last_activity_at) AS last_active_at FROM `+sessionActivity+`
            WHERE (?1='' OR project_id=?1) AND (?2='' OR workspace_id=?2) GROUP BY workspace_id
        )
        SELECT r.id,r.path,COALESCE(usage.count,0),COALESCE(last_active_at,0)
        FROM (
            SELECT id,path FROM workspace_roots WHERE ?6=''
            UNION ALL
            SELECT key,value FROM json_each(NULLIF(?6,''))
        ) r LEFT JOIN usage ON r.id=usage.workspace_id
        WHERE (?2='' OR r.id=?2) AND (usage.count>0 OR ((?2!='' OR ?6!='') AND ?1=''))
          AND (?3='' OR (COALESCE(last_active_at,0),r.id)<(?4,?3))
        ORDER BY COALESCE(last_active_at,0) DESC,r.id DESC LIMIT ?5`,
			q.ProjectID, q.WorkspaceID, q.AfterID, q.AfterActivity, q.Limit, roots)
		if err != nil {
			return nil, fmt.Errorf("persistence: read workspace usage: %w", err)
		}
		defer rows.Close()
		usage := make([]workspace.SessionUsage, 0)
		for rows.Next() {
			var value workspace.SessionUsage
			var id, path string
			var activeAt int64
			if err := rows.Scan(&id, &path, &value.SessionCount, &activeAt); err != nil {
				return nil, err
			}
			value.Workspace, err = session.NewWorkspace(id, path)
			if err != nil {
				return nil, err
			}
			if value.SessionCount > 0 {
				value.LastActiveAt = time.Unix(0, activeAt).UTC()
			}
			usage = append(usage, value)
		}
		return usage, rows.Err()
	})
}

func (s *SessionStore) Exists(ctx context.Context, id identity.SessionID) (bool, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (bool, error) {
		if err := validateResource("check session existence", id); err != nil {
			return false, err
		}
		var exists bool
		if err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id = ?)`, id).Scan(&exists); err != nil {
			return false, fmt.Errorf("persistence: session exists: %w", err)
		}
		return exists, nil
	})
}

func (s *SessionStore) Get(ctx context.Context, id identity.SessionID) (session.Session, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (session.Session, error) {
		if err := validateResource("read session", id); err != nil {
			return session.Session{}, err
		}
		row := s.db.connection(ctx).QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE id = ?`, id)
		sess, err := rowToSession(row)
		if errors.Is(err, sql.ErrNoRows) {
			return session.Session{}, session.ErrNotFound
		}
		if err != nil {
			return session.Session{}, fmt.Errorf("persistence: get session: %w", err)
		}
		return sess, nil
	})
}

func (s *SessionStore) BoundWorkspacePaths(ctx context.Context) ([]string, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]string, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT DISTINCT path FROM workspace_roots JOIN sessions ON workspace_id=workspace_roots.id`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var paths []string
		for rows.Next() {
			var path string
			if err := rows.Scan(&path); err != nil {
				return nil, err
			}
			paths = append(paths, path)
		}
		return paths, rows.Err()
	})
}

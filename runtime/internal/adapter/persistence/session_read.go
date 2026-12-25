package persistence

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

// A filter, a page position and a single-session read must describe the same
// tree. Metadata edits never move a session ahead of newer conversations.
const sessionCatalog = `(
 SELECT sessions.*, p.favorite, p.version AS preferences_version,
    MAX(created_at, COALESCE((SELECT MAX(updated_at) FROM runs WHERE session_id = sessions.id), created_at),
        COALESCE((SELECT MAX(started_at) FROM visible_model_calls WHERE session_id = sessions.id AND run_id IS NOT NULL), created_at)) AS last_activity_at,
    COALESCE((SELECT state FROM ` + nonTerminalRuns + ` AND session_id = sessions.id
        ORDER BY state = '` + string(run.Running) + `' DESC LIMIT 1), '` + string(session.ActivityIdle) + `') AS activity,
    (SELECT run_id FROM runs WHERE session_id = sessions.id AND ` + rootRunPredicate + ` ORDER BY state = 'finished', ` + runCatalogOrder + ` LIMIT 1) AS latest_root_id,
    (SELECT run_id FROM runs WHERE session_id=sessions.id AND ` + rootRunPredicate + ` AND state='finished' ORDER BY ` + runCatalogOrder + ` LIMIT 1) AS settled_root_id
 FROM sessions JOIN session_preferences p ON p.session_id=sessions.id
) AS catalog`

const failedChild = `child.root_run_id != '' AND child.outcome IN ('` + string(runoutcome.Failed) + `','` + string(runoutcome.TimedOut) + `','` + string(runoutcome.Lost) + `')`

const catalogFailure = `EXISTS(SELECT 1 FROM runs AS child WHERE child.root_run_id = catalog.latest_root_id AND child.session_id = catalog.id AND ` + failedChild + `)`
const catalogFields = `history_id, favorite, preferences_version, last_activity_at, activity, ` + catalogFailure

func (s *SessionStore) CatalogVersion(ctx context.Context) (int64, error) {
	return scopedValue(ctx, s.db.read, func(tx context.Context) (int64, error) {
		var through int64
		err := s.db.connection(tx).QueryRowContext(tx, `SELECT coalesce(max(version),0) FROM session_preferences`).Scan(&through)
		return through, err
	})
}

func (s *SessionStore) ListPage(ctx context.Context, read session.CatalogRead, through int64) ([]sessions.CatalogEntry, error) {
	if err := read.Validate(); err != nil {
		return nil, fmt.Errorf("sqlite: list sessions: %w", err)
	}
	filter := read.Filter()
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]sessions.CatalogEntry, error) {
		query := `SELECT ` + sessionColumns + `, ` + catalogFields + ` FROM ` + sessionCatalog
		predicates := []string{"preferences_version<=?"}
		args := []any{through}
		if search, present := filter.Search(); present {
			predicates = append(predicates, `(instr(title_search, ?) > 0 OR instr((SELECT path_search FROM workspace_roots WHERE id=workspace_id), ?) > 0)`)
			args = append(args, search, search)
		}
		if prefix, present := filter.IDPrefix(); present {
			// No valid UTF-8 suffix reaches 0xff under the ID's binary collation.
			predicates = append(predicates, `id BETWEEN ? AND (? || X'ff')`)
			args = append(args, prefix, prefix)
		}
		if workspaceID, present := filter.WorkspaceID(); present {
			predicates = append(predicates, `workspace_id = ?`)
			args = append(args, workspaceID)
		}
		if project, present := filter.Project(); present {
			predicates = append(predicates, `project_id = ?`)
			args = append(args, project.String())
		}
		if favorite := filter.Favorite(); favorite != nil {
			predicates = append(predicates, `favorite = ?`)
			args = append(args, boolToInt(*favorite))
		}
		if activity := filter.Activity(); activity != "" {
			if activity == session.ActivityStopping || activity == session.ActivityRecovering {
				activity = session.ActivityRunning
			}
			predicates = append(predicates, `activity = ?`)
			args = append(args, activity)
		}
		if failed := filter.HasFailedChild(); failed != nil {
			predicates = append(predicates, catalogFailure+` = ?`)
			args = append(args, boolToInt(*failed))
		}
		if after, present := read.After(); present {
			predicates = append(predicates, `(favorite, last_activity_at, id) < (?, ?, ?)`)
			args = append(args, boolToInt(after.Favorite()), after.LastActivityAt().UnixNano(), after.ID())
		}
		query += ` WHERE ` + strings.Join(predicates, ` AND `)
		query += ` ORDER BY favorite DESC, last_activity_at DESC, id DESC LIMIT ?`
		args = append(args, read.Limit())
		rows, err := s.db.connection(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("sqlite: list sessions: %w", err)
		}
		defer rows.Close()
		out := make([]sessions.CatalogEntry, 0)
		for rows.Next() {
			var entry sessions.CatalogEntry
			var activityAt int64
			sess, err := rowToSession(rows, &entry.HistoryID, &entry.Preferences.Favorite, &entry.Preferences.Version, &activityAt, &entry.Activity, &entry.HasFailedChild)
			if err != nil {
				return nil, err
			}
			entry.Session = sess
			entry.LastActivityAt = time.Unix(0, activityAt).UTC()
			out = append(out, entry)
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

func (s *SessionStore) Workspace(ctx context.Context, id string) (session.Workspace, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (session.Workspace, error) {
		var path string
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT path FROM workspace_roots WHERE id=?`, id).Scan(&path)
		if errors.Is(err, sql.ErrNoRows) {
			return session.Workspace{}, workspace.ErrPathOutsideRoot
		}
		if err != nil {
			return session.Workspace{}, fmt.Errorf("sqlite: read workspace: %w", err)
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
            SELECT workspace_id,COUNT(*) AS count, MAX(last_activity_at) AS last_active_at FROM `+sessionCatalog+`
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
			return nil, fmt.Errorf("sqlite: read workspace usage: %w", err)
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

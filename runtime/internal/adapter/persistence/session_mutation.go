package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/frame/runtime/sqlite"
)

func (s *SessionStore) Insert(ctx context.Context, value session.Session) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		firstRevision := exactint.First().Value()
		if value.Revision() != firstRevision {
			return fmt.Errorf("sqlite: initial Session revision is %d, want %d: %w", value.Revision(), firstRevision, session.ErrInvalid)
		}
		if err := s.execInsert(ctx, s.db.connection(ctx), value); err != nil {
			return err
		}
		return nil
	})
}

// The preference version is also the catalog insertion position. Moving
// between pinned and unpinned lists must not duplicate an already seen row.
func (s *SessionStore) SetFavorite(ctx context.Context, id identity.SessionID, next sessions.Preferences) (sessions.Preferences, error) {
	return scopedValue(ctx, s.db.write, func(ctx context.Context) (sessions.Preferences, error) {
		var saved sessions.Preferences
		err := s.db.connection(ctx).QueryRowContext(ctx, `INSERT INTO session_preferences(session_id,favorite)
            SELECT session_id,? FROM session_preferences WHERE session_id=? AND CAST(version AS TEXT)=?
            ON CONFLICT(session_id) DO UPDATE SET favorite=excluded.favorite,version=excluded.version
            RETURNING favorite,version`, boolToInt(next.Favorite), id, next.Version).Scan(&saved.Favorite, &saved.Version)
		if errors.Is(err, sql.ErrNoRows) {
			found, err := s.Exists(ctx, id)
			if err != nil {
				return sessions.Preferences{}, err
			}
			if !found {
				return sessions.Preferences{}, session.ErrNotFound
			}
			return sessions.Preferences{}, session.ErrRevisionConflict
		}
		return saved, err
	})
}

func (s *SessionStore) SetDefaults(ctx context.Context, id identity.SessionID, next session.Defaults) (session.Defaults, error) {
	return scopedValue(ctx, s.db.write, func(ctx context.Context) (session.Defaults, error) {
		err := s.db.connection(ctx).QueryRowContext(ctx, `UPDATE sessions
 SET provider=?,model=?,reasoning_effort=?,max_model_calls=?,defaults_version=lower(hex(randomblob(16)))
 WHERE id=? AND defaults_version=? RETURNING defaults_version`,
			next.Selection.Provider(), next.Selection.Model(), next.Selection.ReasoningEffort(), next.MaxModelCalls, id, next.Version).Scan(&next.Version)
		if errors.Is(err, sql.ErrNoRows) {
			found, err := s.Exists(ctx, id)
			if err != nil {
				return session.Defaults{}, err
			}
			if !found {
				return session.Defaults{}, session.ErrNotFound
			}
			return session.Defaults{}, session.ErrRevisionConflict
		}
		return next, err
	})
}

func (s *SessionStore) Save(ctx context.Context, change session.Replacement) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		expected, replacing := change.Expected()
		if !replacing {
			return fmt.Errorf("sqlite: initial Session replacement passed to Save: %w", session.ErrInvalid)
		}
		expectedRevision := expected.Revision()
		replacement := change.State()
		snapshot := replacement.Snapshot()
		titleSearch, err := session.NormalizeCatalogText(snapshot.Title)
		if err != nil {
			return fmt.Errorf("sqlite: normalize Session title search material: %w", err)
		}
		if err := recordWorkspace(ctx, s.db.connection(ctx), snapshot.Workspace); err != nil {
			return err
		}
		result, err := s.db.connection(ctx).ExecContext(ctx, `UPDATE sessions SET
		title = ?, title_search = ?, workspace_id = NULLIF(?,''), project_id = ?, parent_id = ?, created_at = ?, updated_at = ?,
		isolated = ?, revision = ?
		WHERE id = ? AND revision = ?`, snapshot.Title, titleSearch, snapshot.Workspace.ID(), storedProject(snapshot.Project), snapshot.ParentID, snapshot.CreatedAt.UnixNano(), snapshot.UpdatedAt.UnixNano(), boolToInt(snapshot.Isolated), snapshot.Revision, snapshot.ID, expectedRevision)
		if err != nil {
			return fmt.Errorf("sqlite: save Session: %w", err)
		}
		written, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("sqlite: inspect Session save: %w", err)
		}
		if written == 1 {
			return nil
		}
		if _, err := s.Get(ctx, snapshot.ID); errors.Is(err, session.ErrNotFound) {
			return session.ErrNotFound
		} else if err != nil {
			return err
		}
		return session.ErrRevisionConflict
	})
}

func (s *SessionStore) Delete(ctx context.Context, id identity.SessionID) error {
	if err := validateResource("delete Session", id); err != nil {
		return err
	}
	return s.db.write(ctx, func(ctx context.Context) error {
		if _, err := s.db.connection(ctx).ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id); err != nil {
			return fmt.Errorf("sqlite: delete Session: %w", err)
		}
		return nil
	})
}

func (s *SessionStore) execInsert(ctx context.Context, executor sqlite.Executor, value session.Session) error {
	snapshot := value.Snapshot()
	titleSearch, err := session.NormalizeCatalogText(snapshot.Title)
	if err != nil {
		return fmt.Errorf("sqlite: normalize Session title search material: %w", err)
	}
	if err := recordWorkspace(ctx, executor, snapshot.Workspace); err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO sessions(`+sessionInsertColumns+`) VALUES (?, ?, ?, NULLIF(?,''), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, snapshot.ID, snapshot.Title, titleSearch, snapshot.Workspace.ID(), storedProject(snapshot.Project), snapshot.ParentID, snapshot.CreatedAt.UnixNano(), snapshot.UpdatedAt.UnixNano(), snapshot.Defaults.Selection.Provider(), snapshot.Defaults.Selection.Model(), snapshot.Defaults.Selection.ReasoningEffort(), boolToInt(snapshot.Isolated), snapshot.Revision, snapshot.Defaults.MaxModelCalls)
	if err != nil {
		return fmt.Errorf("sqlite: insert Session: %w", err)
	}
	if _, err := executor.ExecContext(ctx, `INSERT INTO session_preferences(session_id) VALUES (?)`, snapshot.ID); err != nil {
		return fmt.Errorf("sqlite: initialize session preferences: %w", err)
	}
	return nil
}

func recordWorkspace(ctx context.Context, executor sqlite.Executor, root session.Workspace) error {
	if root.Empty() {
		return nil
	}
	if err := root.Validate(); err != nil {
		return err
	}
	search, err := session.NormalizeCatalogText(root.Path())
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO workspace_roots(id,path,path_search) VALUES (?,?,?) ON CONFLICT(id) DO NOTHING`, root.ID(), root.Path(), search)
	if err != nil {
		return fmt.Errorf("sqlite: register workspace: %w", err)
	}
	return nil
}

func (s *SessionStore) RegisterWorkspace(ctx context.Context, root session.Workspace) error {
	return s.db.write(ctx, func(tx context.Context) error { return recordWorkspace(tx, s.db.connection(tx), root) })
}

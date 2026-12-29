package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/exactint"
	"github.com/Tangerg/flame/sdk/go/identity"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

func (s *SessionStore) Insert(ctx context.Context, value session.Session) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		return s.insert(ctx, value, false)
	})
}

// A new preference version puts this listing beyond open cursors. Unpinning
// and discarding recent history can both move an already seen row backwards.
const relistSession = `INSERT OR REPLACE INTO session_preferences(session_id, favorite)
    SELECT session_id, coalesce(?, favorite) FROM session_preferences WHERE session_id=?`

func (s *SessionStores) replaceHistory(ctx context.Context, id identity.SessionID, favorite *bool) error {
	conn := s.db.connection(ctx)
	if _, err := conn.ExecContext(ctx, `UPDATE sessions SET history_id=lower(hex(randomblob(16))) WHERE id=?`, id); err != nil {
		return err
	}
	_, err := conn.ExecContext(ctx, relistSession, favorite, id)
	return err
}

func (s *SessionStore) SetFavorite(ctx context.Context, id identity.SessionID, next sessions.Preferences) (sessions.Preferences, error) {
	return scopedValue(ctx, s.db.write, func(ctx context.Context) (sessions.Preferences, error) {
		var saved sessions.Preferences
		err := s.db.connection(ctx).QueryRowContext(ctx, relistSession+` AND CAST(version AS TEXT)=?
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
			return fmt.Errorf("persistence: initial session replacement passed to Save: %w", session.ErrInvalid)
		}
		expectedRevision := expected.Revision()
		replacement := change.State()
		snapshot := replacement.Snapshot()
		titleSearch, err := session.NormalizeCatalogText(snapshot.Title)
		if err != nil {
			return fmt.Errorf("persistence: normalize session title search material: %w", err)
		}
		if err := recordWorkspace(ctx, s.db.connection(ctx), snapshot.Workspace); err != nil {
			return err
		}
		result, err := s.db.connection(ctx).ExecContext(ctx, `UPDATE sessions SET
		title = ?, title_search = ?, workspace_id = NULLIF(?,''), project_id = ?, parent_id = ?, created_at = ?, updated_at = ?,
		isolated = ?, revision = ?
		WHERE id = ? AND revision = ?`, snapshot.Title, titleSearch, snapshot.Workspace.ID(), storedProject(snapshot.Project), snapshot.ParentID, snapshot.CreatedAt.UnixNano(), snapshot.UpdatedAt.UnixNano(), boolToInt(snapshot.Isolated), snapshot.Revision, snapshot.ID, expectedRevision)
		if err != nil {
			return fmt.Errorf("persistence: save session: %w", err)
		}
		written, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("persistence: inspect session save: %w", err)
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
	if err := validateResource("delete session", id); err != nil {
		return err
	}
	return s.db.write(ctx, func(ctx context.Context) error {
		if _, err := s.db.connection(ctx).ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id); err != nil {
			return fmt.Errorf("persistence: delete session: %w", err)
		}
		return nil
	})
}

func (s *SessionStore) insert(ctx context.Context, value session.Session, favorite bool) error {
	firstRevision := exactint.First().Value()
	if value.Revision() != firstRevision {
		return fmt.Errorf("persistence: initial session revision is %d, want %d: %w", value.Revision(), firstRevision, session.ErrInvalid)
	}
	executor := s.db.connection(ctx)
	snapshot := value.Snapshot()
	titleSearch, err := session.NormalizeCatalogText(snapshot.Title)
	if err != nil {
		return fmt.Errorf("persistence: normalize session title search material: %w", err)
	}
	if err := recordWorkspace(ctx, executor, snapshot.Workspace); err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO sessions(`+sessionInsertColumns+`) VALUES (?, ?, ?, NULLIF(?,''), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, snapshot.ID, snapshot.Title, titleSearch, snapshot.Workspace.ID(), storedProject(snapshot.Project), snapshot.ParentID, snapshot.CreatedAt.UnixNano(), snapshot.UpdatedAt.UnixNano(), snapshot.Defaults.Selection.Provider(), snapshot.Defaults.Selection.Model(), snapshot.Defaults.Selection.ReasoningEffort(), boolToInt(snapshot.Isolated), snapshot.Revision, snapshot.Defaults.MaxModelCalls)
	if err != nil {
		return fmt.Errorf("persistence: insert session: %w", err)
	}
	if _, err := executor.ExecContext(ctx, `INSERT INTO session_preferences(session_id,favorite) VALUES (?,?)`, snapshot.ID, boolToInt(favorite)); err != nil {
		return fmt.Errorf("persistence: initialize session preferences: %w", err)
	}
	return nil
}

func recordWorkspace(ctx context.Context, executor framesqlite.Executor, root session.Workspace) error {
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
		return fmt.Errorf("persistence: register workspace: %w", err)
	}
	return nil
}

func (s *SessionStore) RegisterWorkspace(ctx context.Context, root session.Workspace) error {
	return s.db.write(ctx, func(ctx context.Context) error { return recordWorkspace(ctx, s.db.connection(ctx), root) })
}

func (s *SessionStore) CheckBinding(ctx context.Context, id identity.SessionID) error {
	return s.db.read(ctx, func(ctx context.Context) error {
		var used bool
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT
          EXISTS(SELECT 1 FROM runs WHERE session_id=?1)
          OR EXISTS(SELECT 1 FROM history_items WHERE session_id=?1)
          OR EXISTS(SELECT 1 FROM messages WHERE session_id=?1)
          OR EXISTS(SELECT 1 FROM goals WHERE session_id=?1)
          OR EXISTS(SELECT 1 FROM pending_workspace_mutations WHERE session_id=?1)
        `, id).Scan(&used)
		if err != nil {
			return fmt.Errorf("persistence: check session binding: %w", err)
		}
		if used {
			return session.ErrBindingLocked
		}
		return nil
	})
}

func (s *SessionStore) SaveCatalogEntry(ctx context.Context, change session.Replacement, historyID string) (sessions.CatalogEntry, error) {
	return scopedValue(ctx, s.db.write, func(ctx context.Context) (sessions.CatalogEntry, error) {
		id := change.State().ID()
		var same bool
		if err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id=? AND history_id=?)`, id, historyID).Scan(&same); err != nil {
			return sessions.CatalogEntry{}, err
		}
		if !same {
			return sessions.CatalogEntry{}, session.ErrRevisionConflict
		}
		if change.ChangesBinding() {
			if err := s.CheckBinding(ctx, id); err != nil {
				return sessions.CatalogEntry{}, err
			}
		}
		if err := s.Save(ctx, change); err != nil {
			return sessions.CatalogEntry{}, err
		}
		return s.CatalogEntry(ctx, change.State().ID())
	})
}

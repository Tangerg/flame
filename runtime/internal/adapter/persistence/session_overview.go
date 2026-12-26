package persistence

import (
	"context"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (s *SessionStore) CatalogEntry(ctx context.Context, id identity.SessionID) (sessions.CatalogEntry, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (sessions.CatalogEntry, error) {
		value, err := s.Get(ctx, id)
		if err != nil {
			return sessions.CatalogEntry{}, err
		}
		return s.entryFor(ctx, value)
	})
}

func (s *SessionStore) CheckBinding(ctx context.Context, id identity.SessionID) error {
	return s.db.read(ctx, func(tx context.Context) error {
		var used bool
		err := s.db.connection(tx).QueryRowContext(tx, `SELECT
          EXISTS(SELECT 1 FROM runs WHERE session_id=?1)
          OR EXISTS(SELECT 1 FROM history_items WHERE session_id=?1)
          OR EXISTS(SELECT 1 FROM messages WHERE session_id=?1)
          OR EXISTS(SELECT 1 FROM goals WHERE session_id=?1)
          OR EXISTS(SELECT 1 FROM pending_workspace_mutations WHERE session_id=?1)
        `, id).Scan(&used)
		if err != nil {
			return fmt.Errorf("sqlite: check session binding: %w", err)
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

func (s *SessionStore) entryFor(ctx context.Context, value session.Session) (sessions.CatalogEntry, error) {
	entries := []sessions.CatalogEntry{{Session: value}}
	entry := &entries[0]
	var activityAt int64
	err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT `+catalogFields+` FROM `+sessionCatalog+` WHERE id=?`, value.ID()).Scan(&entry.HistoryID, &entry.Preferences.Favorite, &entry.Preferences.Version, &activityAt, &entry.Activity, &entry.HasFailedChild)
	if err != nil {
		return sessions.CatalogEntry{}, fmt.Errorf("sqlite: load session catalog: %w", err)
	}
	entry.LastActivityAt = time.Unix(0, activityAt).UTC()
	err = s.readRunOverviews(ctx, entries)
	return entries[0], err
}

// Session metadata and its Run overview belong to the same database snapshot.
func (s *SessionStore) readRunOverviews(ctx context.Context, entries []sessions.CatalogEntry) error {
	if len(entries) == 0 {
		return nil
	}
	byID := make(map[identity.SessionID]*sessions.RunOverview, len(entries))
	args := make([]any, len(entries))
	for i := range entries {
		id := entries[i].Session.ID()
		byID[id] = &entries[i].RunOverview
		args[i] = id
	}
	if err := s.db.eachRow(ctx, `WITH selected AS MATERIALIZED (
        SELECT latest_root_id,settled_root_id FROM `+sessionCatalog+` WHERE id IN (`+placeholders(len(args))+`)
    )
    SELECT `+runColumns+`, COALESCE(json_array_length(i.pending, '$.interrupts'), 0) FROM runs AS r `+runReadJoins+`
        WHERE r.run_id IN (SELECT latest_root_id FROM selected UNION SELECT settled_root_id FROM selected)`, args, func(row scanRow) error {
		var open int
		root, err := scanRunRow(row, requirePendingSet, &open)
		if err != nil {
			return err
		}
		overview := byID[root.SessionID()]
		if root.State().IsTerminal() {
			overview.LastRoot = &root
		} else {
			overview.ActiveRoot, overview.OpenRequests = &root, open
		}
		return nil
	}); err != nil {
		return fmt.Errorf("sqlite: read session roots: %w", err)
	}
	return nil
}

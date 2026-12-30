package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

const failedChild = `child.parent_run_id IS NOT NULL AND child.outcome IN ('` + string(runoutcome.Failed) + `','` + string(runoutcome.TimedOut) + `','` + string(runoutcome.Lost) + `')`

const catalogFailure = `EXISTS(SELECT 1 FROM runs AS child WHERE child.root_run_id = coalesce(catalog.active_root_id, catalog.last_root_id) AND child.session_id = catalog.id AND ` + failedChild + `)`

// The active tree owns current requests and child failures. Its admission
// leaves the last settled outcome visible until the new root ends.
const catalogQuery = `SELECT ` + sessionColumns + `,
    history_id, favorite, preferences_version, last_activity_at, inherited_root,
    active_root_id, active_segment_id, requests, last_root_id, last_root_seq, ending, ` + catalogFailure + `
 FROM (
    SELECT s.*, p.favorite, p.version AS preferences_version,
        active.run_id AS active_root_id, active.active_segment_id, ` + pendingRequestCount + ` AS requests,
        settled.run_id AS last_root_id, coalesce(settled.seq,0) AS last_root_seq, settled.ending,
        CASE WHEN s.inherited_through>0 THEN (
            SELECT run_id FROM runs WHERE session_id=s.id AND ` + rootRunPredicate + `
              AND seq<=s.inherited_through ORDER BY seq DESC LIMIT 1
        ) END AS inherited_root
    FROM ` + sessionActivity + ` AS s
    JOIN session_preferences AS p ON p.session_id = s.id
    LEFT JOIN (` + activeRoots + `) AS active ON active.session_id = s.id
    LEFT JOIN interrupts AS i ON i.root_run_id = active.run_id
    LEFT JOIN runs AS settled ON settled.run_id = (
        SELECT run_id FROM runs WHERE session_id = s.id AND ` + rootRunPredicate + `
          AND state = '` + string(run.Finished) + `' ORDER BY seq DESC LIMIT 1)
 ) AS catalog`

func scanCatalogEntry(row scanRow) (sessions.CatalogEntry, error) {
	var entry sessions.CatalogEntry
	var activityAt int64
	var active runs.ActiveRoot
	var requests sql.Null[int]
	var last identity.RunID
	var ordinal int64
	var ending *runEndingRow
	value, err := rowToSession(row, &entry.HistoryID, &entry.Preferences.Favorite, &entry.Preferences.Version, &activityAt, &entry.InheritedThrough,
		&active.ID, &active.SegmentID, &requests, &last, &ordinal, runEnding.Into(&ending), &entry.HasFailedChild)
	if err != nil {
		return sessions.CatalogEntry{}, err
	}
	entry.Session = value
	entry.LastActivityAt = time.Unix(0, activityAt).UTC()
	if !active.ID.IsZero() {
		if err := requirePendingSet.check(active.ID, active.State(), requests.Valid); err != nil {
			return sessions.CatalogEntry{}, err
		}
		entry.ActiveRoot, entry.OpenRequests = &active, requests.V
	}
	if ending != nil {
		evidence, err := ending.ending()
		if err != nil {
			return sessions.CatalogEntry{}, fmt.Errorf("decode ending for run %q: %w", last, err)
		}
		entry.LastRoot = &sessions.SettledRoot{ID: last, Ordinal: ordinal, Ending: evidence}
	}
	return entry, nil
}

func (s *SessionStore) CatalogEntry(ctx context.Context, id identity.SessionID) (sessions.CatalogEntry, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (sessions.CatalogEntry, error) {
		entry, err := scanCatalogEntry(s.db.connection(ctx).QueryRowContext(ctx, catalogQuery+` WHERE id=?`, id))
		if errors.Is(err, sql.ErrNoRows) {
			return sessions.CatalogEntry{}, session.ErrNotFound
		}
		if err != nil {
			return sessions.CatalogEntry{}, fmt.Errorf("persistence: read session card: %w", err)
		}
		return entry, nil
	})
}

func (s *SessionStore) CatalogVersion(ctx context.Context) (int64, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (int64, error) {
		var through int64
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT coalesce(max(version),0) FROM session_preferences`).Scan(&through)
		return through, err
	})
}

func (s *SessionStore) ListPage(ctx context.Context, read sessions.CatalogRead) ([]sessions.CatalogEntry, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]sessions.CatalogEntry, error) {
		predicates := []string{"preferences_version<=?"}
		args := []any{read.Through}
		if search := read.Search; search != "" {
			predicates = append(predicates, `(instr(title_search, ?) > 0 OR instr((SELECT path_search FROM workspace_roots WHERE id=workspace_id), ?) > 0)`)
			args = append(args, search, search)
		}
		if prefix := read.IDPrefix; prefix != "" {
			// No valid UTF-8 suffix reaches 0xff under the ID's binary collation.
			predicates = append(predicates, `id BETWEEN ? AND (? || X'ff')`)
			args = append(args, prefix, prefix)
		}
		if workspaceID := read.WorkspaceID; workspaceID != "" {
			predicates = append(predicates, `workspace_id = ?`)
			args = append(args, workspaceID)
		}
		if project := read.Project; !project.IsZero() {
			predicates = append(predicates, `project_id = ?`)
			args = append(args, project.String())
		}
		if favorite := read.Favorite; favorite != nil {
			predicates = append(predicates, `favorite = ?`)
			args = append(args, boolToInt(*favorite))
		}
		// A stop may belong to a parked root. Only the absence of a root
		// is enough to identify the exact activity in storage.
		switch read.Activity {
		case "":
		case sessions.ActivityIdle:
			predicates = append(predicates, "active_root_id IS NULL")
		default:
			predicates = append(predicates, "active_root_id IS NOT NULL")
		}
		if failed := read.HasFailedChild; failed != nil {
			predicates = append(predicates, catalogFailure+` = ?`)
			args = append(args, boolToInt(*failed))
		}
		if after := read.After; after != nil {
			predicates = append(predicates, `(favorite, last_activity_at, id) < (?, ?, ?)`)
			args = append(args, boolToInt(after.Favorite), after.LastActivityAt.UnixNano(), after.ID)
		}
		query := catalogQuery + ` WHERE ` + strings.Join(predicates, ` AND `)
		query += ` ORDER BY favorite DESC, last_activity_at DESC, id DESC LIMIT ?`
		args = append(args, read.Limit)
		var entries []sessions.CatalogEntry
		err := s.db.eachRow(ctx, query, args, func(row scanRow) error {
			entry, err := scanCatalogEntry(row)
			if err != nil {
				return err
			}
			entries = append(entries, entry)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("persistence: list sessions: %w", err)
		}
		return entries, nil
	})
}

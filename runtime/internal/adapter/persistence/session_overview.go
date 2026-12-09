package persistence

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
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

func (s *SessionStore) SaveCatalogEntry(ctx context.Context, change session.Replacement) (sessions.CatalogEntry, error) {
	return scopedValue(ctx, s.db.write, func(ctx context.Context) (sessions.CatalogEntry, error) {
		if err := s.Save(ctx, change); err != nil {
			return sessions.CatalogEntry{}, err
		}
		return s.entryFor(ctx, change.State())
	})
}

func (s *SessionStore) entryFor(ctx context.Context, value session.Session) (sessions.CatalogEntry, error) {
	entries := []sessions.CatalogEntry{{Session: value}}
	err := s.readRunOverviews(ctx, entries)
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
	selected := strings.TrimSuffix(strings.Repeat("(?), ", len(args)), ", ")
	rows, err := s.db.connection(ctx).QueryContext(ctx, `WITH selected(session_id) AS (VALUES `+selected+`),
		latest_roots(session_id, run_id) AS MATERIALIZED (
		  SELECT selected.session_id, (
			SELECT root.run_id FROM runs AS root
			 WHERE root.session_id = selected.session_id AND root.`+rootRunPredicate+`
			 ORDER BY root.created_at DESC, root.run_id DESC LIMIT 1
		  ) FROM selected
		)
		SELECT DISTINCT session_id, state, '', '', 0 AS finished_at, '', '', 0
		  FROM runs
		 WHERE `+nonTerminalRunPredicate+` AND session_id IN (SELECT session_id FROM selected)
		UNION ALL
		SELECT latest.session_id, latest.state, latest.run_id, latest.outcome, latest.finished_at, '', '', latest.updated_at
		  FROM latest_roots JOIN runs AS latest ON latest.run_id = latest_roots.run_id
		UNION ALL
		SELECT child.session_id, child.state, child.run_id, child.outcome, child.finished_at, child.root_run_id,
			CASE WHEN json_type(launch.payload, '$.tool.arguments.summary') = 'text'
			     THEN json_extract(launch.payload, '$.tool.arguments.summary') ELSE '' END, 0
		  FROM latest_roots JOIN runs AS child ON child.root_run_id = latest_roots.run_id AND child.session_id = latest_roots.session_id
		  LEFT JOIN history_items AS launch ON launch.item_id = child.spawned_by_item_id
		 WHERE child.root_run_id != '' AND child.outcome IN (?, ?, ?)
		 ORDER BY finished_at DESC, 3 DESC`, append(args, runoutcome.Failed, runoutcome.TimedOut, runoutcome.Lost)...)
	if err != nil {
		return fmt.Errorf("sqlite: read Session Run overviews: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var sessionID identity.SessionID
		var rawState, taskLabel string
		var result sessions.RootOutcome
		var rootRunID identity.RunID
		var finishedAt, rootUpdatedAt int64
		if err := rows.Scan(&sessionID, &rawState, &result.RunID, &result.Type, &finishedAt, &rootRunID, &taskLabel, &rootUpdatedAt); err != nil {
			return fmt.Errorf("sqlite: scan Session Run overview: %w", err)
		}
		state, err := parseRunState(rawState)
		if err != nil {
			return err
		}
		overview := byID[sessionID]
		if !result.RunID.IsZero() && rootRunID.IsZero() {
			overview.LatestRootRunUpdatedAt = time.Unix(0, rootUpdatedAt).UTC()
		}
		switch state {
		case run.Running:
			overview.Activity = sessions.ActivityRunning
		case run.Waiting:
			if overview.Activity == sessions.ActivityIdle {
				overview.Activity = sessions.ActivityWaiting
			}
		case run.Finished:
			if !result.Type.Valid() {
				return fmt.Errorf("sqlite: unknown Run outcome %q", result.Type)
			}
			result.FinishedAt = time.Unix(0, finishedAt).UTC()
			if rootRunID.IsZero() {
				overview.LastRootOutcome = &result
			} else {
				overview.ChildFailures = append(overview.ChildFailures, sessions.ChildFailure{
					RootOutcome: result, RootRunID: rootRunID, TaskLabel: strings.TrimSpace(taskLabel),
				})
			}
		}
	}
	return rows.Err()
}

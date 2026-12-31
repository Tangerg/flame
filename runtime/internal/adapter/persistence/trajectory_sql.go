package persistence

import (
	"context"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

// Select keys before reading payloads. A single Item may carry a large offloaded
// result, and only evidence in the requested window belongs in memory.
const trajectoryKeys = `SELECT occurred_at, kind, id FROM (
	SELECT created_at AS occurred_at, '` + string(sessions.TrajectoryKindRun) + `' AS kind, run_id AS id, run_id
	  FROM runs WHERE session_id = ?1
	UNION ALL
	SELECT started_at, '` + string(sessions.TrajectoryKindModelCall) + `', id, run_id
	  FROM visible_model_calls WHERE session_id = ?1
	UNION ALL
	SELECT occurred_at, '` + string(sessions.TrajectoryKindItem) + `', item_id, run_id
	  FROM history_items WHERE session_id = ?1 AND json_extract(payload,'$.kind')!='reasoning'
) AS evidence WHERE 1 = 1`

func (s *SessionStore) PageTrajectory(ctx context.Context, filter sessions.TrajectoryFilter, anchor *sessions.TrajectoryPosition, limit int) ([]sessions.TrajectoryEntry, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) ([]sessions.TrajectoryEntry, bool, error) {
		found, err := s.Exists(ctx, filter.SessionID)
		if err != nil {
			return nil, false, err
		}
		if !found {
			return nil, false, session.ErrNotFound
		}
		keys, err := s.trajectoryPositions(ctx, filter, anchor, limit+1)
		if err != nil {
			return nil, false, err
		}
		more := len(keys) > limit
		if more {
			keys = keys[:limit]
		}
		groups := make(map[sessions.TrajectoryKind][]any)
		for _, key := range keys {
			groups[key.Kind] = append(groups[key.Kind], key.ID)
		}
		evidence := make(map[sessions.TrajectoryPosition]sessions.TrajectoryEntry, len(keys))
		for kind, ids := range groups {
			if err := s.readTrajectoryGroup(ctx, kind, ids, evidence); err != nil {
				return nil, false, err
			}
		}
		entries := make([]sessions.TrajectoryEntry, len(keys))
		for i, key := range keys {
			entry, ok := evidence[key]
			if !ok {
				return nil, false, fmt.Errorf("persistence: trajectory %s %q missing from its snapshot", key.Kind, key.ID)
			}
			entries[i] = entry
		}
		return entries, more, nil
	})
}

func (s *SessionStore) trajectoryPositions(ctx context.Context, filter sessions.TrajectoryFilter, anchor *sessions.TrajectoryPosition, limit int) ([]sessions.TrajectoryPosition, error) {
	query := trajectoryKeys
	args := []any{filter.SessionID}
	if !filter.RunID.IsZero() {
		if filter.IncludeChildren {
			query += ` AND run_id IN ` + runSubtree
		} else {
			query += ` AND run_id=?`
		}
		args = append(args, filter.RunID)
	} else if filter.RootsOnly {
		query += ` AND (run_id IS NULL OR EXISTS (
				SELECT 1 FROM runs AS owner WHERE owner.run_id = evidence.run_id AND owner.` + rootRunPredicate + `))`
	}
	if !filter.ItemID.IsZero() {
		query += ` AND kind=? AND id=?`
		args = append(args, sessions.TrajectoryKindItem, filter.ItemID)
	}
	if filter.Kind != "" {
		query += ` AND kind=?`
		kind := filter.Kind
		if kind == sessions.TrajectoryKindToolAttempt {
			kind = sessions.TrajectoryKindItem
		}
		args = append(args, kind)
	}
	if anchor != nil {
		query += ` AND (occurred_at, kind, id) > (?, ?, ?)`
		args = append(args, anchor.OccurredAt.UnixNano(), anchor.Kind, anchor.ID)
	}
	query += ` ORDER BY occurred_at ASC, kind ASC, id ASC LIMIT ?`
	rows, err := s.db.connection(ctx).QueryContext(ctx, query, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("persistence: page trajectory: %w", err)
	}
	defer rows.Close()
	var keys []sessions.TrajectoryPosition
	for rows.Next() {
		var at int64
		var key sessions.TrajectoryPosition
		if err := rows.Scan(&at, &key.Kind, &key.ID); err != nil {
			return nil, fmt.Errorf("persistence: read trajectory key: %w", err)
		}
		key.OccurredAt = time.Unix(0, at).UTC()
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func (s *SessionStore) readTrajectoryGroup(ctx context.Context, kind sessions.TrajectoryKind, ids []any, evidence map[sessions.TrajectoryPosition]sessions.TrajectoryEntry) error {
	var query string
	var scan func(scanRow) (sessions.TrajectoryEntry, error)
	switch kind {
	case sessions.TrajectoryKindRun:
		records, err := s.db.runRecords(ctx, `WHERE r.run_id IN (`+placeholders(len(ids))+`)`, 0, ids...)
		for _, record := range records {
			entry := sessions.TrajectoryRun{RunRecord: record}
			evidence[entry.Position()] = entry
		}
		return err
	case sessions.TrajectoryKindModelCall:
		query = `SELECT m.id,m.started_at,m.run_id,` + effectiveModel + `,m.state FROM visible_model_calls m WHERE m.id`
		scan = func(row scanRow) (sessions.TrajectoryEntry, error) {
			var call sessions.TrajectoryModelCall
			var started int64
			if err := row.Scan(&call.ID, &started, &call.RunID, &call.Model, &call.State); err != nil {
				return nil, err
			}
			call.StartedAt = time.Unix(0, started).UTC()
			return call, nil
		}
	case sessions.TrajectoryKindItem:
		query = itemRecordSQL(visibleTranscriptColumns) + ` AND h.item_id`
		scan = func(row scanRow) (sessions.TrajectoryEntry, error) {
			value, err := readItemRecord(row)
			return sessions.TrajectoryItem{Item: value}, err
		}
	default:
		return fmt.Errorf("persistence: unknown trajectory kind %q", kind)
	}
	rows, err := s.db.connection(ctx).QueryContext(ctx, query+` IN (`+placeholders(len(ids))+`)`, ids...)
	if err != nil {
		return fmt.Errorf("persistence: read trajectory %s: %w", kind, err)
	}
	defer rows.Close()
	for rows.Next() {
		entry, err := scan(rows)
		if err != nil {
			return fmt.Errorf("persistence: decode trajectory %s: %w", kind, err)
		}
		evidence[entry.Position()] = entry
	}
	return rows.Err()
}

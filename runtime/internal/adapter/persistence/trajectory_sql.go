package persistence

import (
	"context"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func trajectorySelection(f sessions.TrajectoryFilter) (string, []any) {
	where := ` WHERE session_id = ?`
	args := []any{f.SessionID}
	if !f.RunID.IsZero() {
		if f.IncludeChildren {
			where += ` AND run_id IN ` + runSubtree
		} else {
			where += ` AND run_id = ?`
		}
		args = append(args, f.RunID)
	} else if !f.IncludeChildren {
		where += ` AND (run_id IS NULL OR run_id IN (
            SELECT run_id FROM runs WHERE session_id = ? AND ` + rootRunPredicate + `))`
		args = append(args, f.SessionID)
	}
	return where, args
}

func (s *SessionStore) TraceRunsAndCalls(ctx context.Context, f sessions.TrajectoryFilter, dst sessions.TrajectoryList) error {
	where, args := trajectorySelection(f)
	if f.Kind == "" || f.Kind == sessions.TrajectoryKindRun {
		if err := s.db.eachRow(ctx, `SELECT run_id, created_at, state FROM runs`+where, args, func(row scanRow) error {
			var id identity.RunID
			var at int64
			var state run.State
			if err := row.Scan(&id, &at, &state); err != nil {
				return err
			}
			dst.TraceRun(id, time.Unix(0, at).UTC(), state)
			return nil
		}); err != nil {
			return err
		}
	}
	if f.Kind != "" && f.Kind != sessions.TrajectoryKindModelCall {
		return nil
	}
	const calls = `SELECT id, run_id, started_at, ` + effectiveModel + `, state FROM visible_model_calls m`
	return s.db.eachRow(ctx, calls+where, args, func(row scanRow) error {
		var id, model string
		var owner identity.RunID
		var at int64
		var state modelcall.State
		if err := row.Scan(&id, &owner, &at, &model, &state); err != nil {
			return err
		}
		dst.TraceCall(id, owner, time.Unix(0, at).UTC(), model, state)
		return nil
	})
}

func (s *SessionStore) ExportRunsAndCalls(ctx context.Context, id identity.SessionID, children bool, dst sessions.TrajectoryExport) error {
	roots := `WHERE r.session_id = ?`
	if !children {
		roots += " AND r." + rootRunPredicate
	}
	if err := s.db.eachRunRecord(ctx, roots, 0, []any{id}, func(record sessions.RunRecord) {
		dst.ExportRun(ctx, record)
	}); err != nil {
		return err
	}
	calls, args := trajectorySelection(sessions.TrajectoryFilter{SessionID: id, IncludeChildren: children})
	// Sort only row IDs in admission order. A sort of whole exchanges
	// copies every request and response into SQLite's temporary storage.
	query := selectModelCall + ` WHERE m.seq IN (SELECT seq FROM visible_model_calls` + calls + `) ORDER BY m.seq`
	return s.db.eachRow(ctx, query, args, func(row scanRow) error {
		call, err := scanModelCall(row)
		if err != nil {
			return err
		}
		return dst.ExportCall(ctx, call)
	})
}

func (t *TranscriptStore) TraceItems(ctx context.Context, f sessions.TrajectoryFilter, dst sessions.TrajectoryItems) error {
	where, args := trajectorySelection(f)
	if !f.ItemID.IsZero() {
		where += " AND item_id = ?"
		args = append(args, f.ItemID)
	}
	if f.Kind != sessions.TrajectoryKindItem {
		// A Tool attempt can outlive its visible Item. Never expose a dangling reference.
		const visible = ` AND started_at IS NOT NULL AND EXISTS (
            SELECT 1 FROM history_items h
            WHERE h.item_id = tool_invocations.item_id AND h.session_id = tool_invocations.session_id
              AND h.run_id = tool_invocations.run_id AND json_extract(h.payload,'$.kind') != 'reasoning')`
		if err := t.db.eachToolAttempt(ctx, where+visible, args, dst.TraceAttempt); err != nil {
			return err
		}
	}
	if f.Kind == sessions.TrajectoryKindToolAttempt {
		return nil
	}
	notes := make(map[identity.ItemID][]annotation.Entry)
	if err := t.db.eachRow(ctx, selectAnnotations+where+" ORDER BY created_at_ns, command_id", args, func(row scanRow) error {
		note, err := scanAnnotation(row)
		if err != nil {
			return err
		}
		id := note.Subject.ItemID
		notes[id] = append(notes[id], note)
		return nil
	}); err != nil {
		return err
	}
	filter := sessions.ItemFilter{
		SessionID: f.SessionID, HistoryID: f.HistoryID, RunID: f.RunID,
		IncludeChildren: f.IncludeChildren, Order: transcript.OldestFirst,
	}
	if !f.ItemID.IsZero() {
		filter.AfterRevision = sessions.ItemRevisions{f.ItemID: 0}
	}
	_, err := t.WalkItems(ctx, filter, sessions.ItemPosition{}, sessions.UnlimitedItems, func(item sessions.ItemRecord) (bool, error) {
		return true, dst.TraceItem(ctx, item, notes[item.ID()])
	})
	return err
}

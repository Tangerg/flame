package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (r *RunStore) reviewRoot(ctx context.Context, s sessions.HistorySelection, latest identity.RunID) (identity.RunID, error) {
	switch s.Position {
	case transcript.Latest:
		return latest, nil
	case transcript.Beginning:
		return identity.RunID{}, nil
	case transcript.Through:
		if s.RunID.IsZero() {
			return identity.RunID{}, transcript.ErrRunNotFound
		}
		return s.RunID, nil
	case transcript.Before:
		var previous identity.RunID
		// A missing target is invalid. The first root has a valid empty prefix.
		err := r.db.connection(ctx).QueryRowContext(ctx, `SELECT
    (SELECT run_id FROM runs WHERE session_id=t.session_id AND parent_run_id IS NULL
      AND seq<t.seq ORDER BY seq DESC LIMIT 1)
    FROM runs t WHERE t.session_id=? AND t.run_id=? AND t.parent_run_id IS NULL`, s.SessionID, s.RunID).Scan(&previous)
		if errors.Is(err, sql.ErrNoRows) {
			return previous, transcript.ErrRunNotFound
		}
		return previous, err
	default:
		return identity.RunID{}, fmt.Errorf("unknown timeline position %q", s.Position)
	}
}

// The last admission in the selected tree is the upper bound for all
// history records. Message marks count original messages, even after compaction.
func (r *RunStore) historyPrefix(ctx context.Context, id identity.SessionID, through identity.RunID) (last int64, messages int, err error) {
	if through.IsZero() {
		return 0, 0, nil
	}
	var mark sql.NullInt64
	err = r.db.connection(ctx).QueryRowContext(ctx, `SELECT
    (SELECT max(seq) FROM runs WHERE root_run_id = r.run_id), r.message_mark
    FROM runs r WHERE r.session_id = ? AND r.run_id = ? AND r.parent_run_id IS NULL`, id, through).Scan(&last, &mark)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, transcript.ErrRunNotFound
	}
	if err != nil {
		return 0, 0, err
	}
	if !mark.Valid {
		return 0, 0, transcript.ErrRunNotFound
	}
	return last, int(mark.Int64), nil
}

func (s *SessionStores) ReadHistoryReview(ctx context.Context, selection sessions.HistorySelection) (sessions.HistoryReview, error) {
	id := selection.SessionID
	var review sessions.HistoryReview
	err := s.readSnapshot(ctx, func(ctx context.Context) error {
		info, err := s.readInfo(ctx, id)
		if err != nil {
			return err
		}
		if review.Basis, err = selection.Basis(info); err != nil {
			return err
		}
		review.Workspace = info.Session.Workspace()
		if review.Boundary.Through, err = s.runs.reviewRoot(ctx, selection, info.LastRootID()); err != nil {
			return err
		}
		last, keep, err := s.runs.historyPrefix(ctx, id, review.Boundary.Through)
		if err != nil {
			return err
		}
		if keep > 0 {
			count, err := s.history.Count(ctx, id)
			if err != nil {
				return err
			}
			if keep > count {
				return transcript.ErrRunNotFound
			}
		}
		if err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT
   count(*) FILTER (WHERE seq <= ?1), count(*) FILTER (WHERE seq > ?1)
   FROM runs WHERE session_id=?2 AND parent_run_id IS NULL`, last, id).Scan(&review.Retained, &review.Removed); err != nil {
			return err
		}

		fork := selection.Destination != nil
		withInputs := selection.Scope != sessions.FilesOnly
		affected := "r.seq > ?"
		if fork {
			affected = "r.seq <= ?"
		}
		return s.db.eachRow(ctx, `SELECT r.run_id,
   CASE WHEN ? THEN (SELECT i.item_id FROM session_inputs i WHERE i.run_id = r.run_id AND i.origin = ?) END,
   CASE WHEN ? THEN (SELECT count(*) FROM session_inputs i, json_each(i.blocks) b
     WHERE i.run_id = r.run_id AND b.value ->> 'kind' IN (?, ?)) ELSE 0 END
   FROM runs r WHERE r.session_id=? AND r.parent_run_id IS NULL AND `+affected+` ORDER BY r.seq`,
			[]any{withInputs && !fork, transcript.UserInputOpening, withInputs, transcript.ImageContent, transcript.AttachmentContent, id, last}, func(row scanRow) error {
				var root identity.RunID
				var opening identity.ItemID
				var count int
				if err := row.Scan(&root, &opening, &count); err != nil {
					return err
				}
				review.AffectedRoots = append(review.AffectedRoots, root)
				if !opening.IsZero() && review.Boundary.Opening.IsZero() {
					review.Boundary.Opening = opening
				}
				review.Attachments += count
				return nil
			})
	})
	return review, err
}

func (s *SessionStores) ReadForkMaterial(ctx context.Context, spec sessions.ForkSpec) (sessions.ForkMaterial, error) {
	id := spec.ParentID
	var material sessions.ForkMaterial
	err := s.readSnapshot(ctx, func(ctx context.Context) error {
		info, err := s.readInfo(ctx, id)
		if err != nil {
			return err
		}
		if err := spec.CheckSource(info); err != nil {
			return err
		}
		material.Session = info.Session
		last, messages, err := s.runs.historyPrefix(ctx, id, spec.FromRunID)
		if err != nil || last == 0 {
			return err
		}
		if material.Messages, err = s.history.readRange(ctx, id, 0, messages); err != nil {
			return err
		}
		if len(material.Messages) != messages {
			return transcript.ErrRunNotFound
		}
		if material.Runs, err = s.runs.historyThrough(ctx, id, last); err != nil {
			return err
		}
		if material.Inputs, err = s.listInputs(ctx, inputSelect+` AND i.seq IN (
   SELECT input.seq FROM runs owner JOIN session_inputs input ON input.run_id=owner.run_id
   WHERE owner.session_id = ? AND owner.seq <= ?)`, id, id, last); err != nil {
			return err
		}
		if material.Items, material.ToolResults, err = s.transcript.forkTranscript(ctx, id, last, material.Inputs); err != nil {
			return err
		}
		material.PlanBoundaries, err = s.plan.listBoundaries(ctx, id, last)
		return err
	})
	return material, err
}

func (r *RunStore) RollbackSuffix(ctx context.Context, id identity.SessionID, through identity.RunID) (int, []identity.RunID, error) {
	return scopedPair(ctx, r.db.read, func(ctx context.Context) (int, []identity.RunID, error) {
		last, keep, err := r.historyPrefix(ctx, id, through)
		if err != nil {
			return 0, nil, err
		}
		var drop []identity.RunID
		err = r.db.eachRow(ctx, `SELECT run_id FROM runs WHERE session_id=? AND seq>? ORDER BY seq`, []any{id, last}, func(row scanRow) error {
			var runID identity.RunID
			if err := row.Scan(&runID); err != nil {
				return err
			}
			drop = append(drop, runID)
			return nil
		})
		return keep, drop, err
	})
}

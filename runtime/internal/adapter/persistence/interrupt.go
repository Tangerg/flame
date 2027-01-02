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
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var (
	pendingSet        = sqljson.New[runs.PendingRecord]("pending")
	previewedProposal = sqljson.New[runs.ApprovalPreview]("proposal")
)

type InterruptStore struct{ db *database }

func newInterruptStore(db *database) *InterruptStore {
	return &InterruptStore{db: db}
}

func (s *InterruptStore) Open(ctx context.Context, pending runs.Pending) error {
	root := pending.Root()
	return s.db.write(ctx, func(ctx context.Context) error {
		result, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO interrupts(pending)
			SELECT ?2 FROM runs AS root
			WHERE root.run_id = ?1 AND root.parent_run_id IS NULL AND NOT EXISTS (
				SELECT 1 FROM json_each(?2, '$.continuations') AS c
				LEFT JOIN runs AS member ON member.run_id = (c.value ->> 'runId')
					AND member.session_id = root.session_id AND member.root_run_id = root.run_id
				WHERE member.run_id IS NULL
			)`, root.RunID, pendingSet.Of(pending.RecordView()))
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: pending root run %q is already claimed", transcript.ErrIdentityConflict, root.RunID)
		}
		if err != nil {
			return fmt.Errorf("persistence: open interrupt: %w", err)
		}
		inserted, err := rowsAffected(result)
		if err != nil {
			return err
		}
		if !inserted {
			return fmt.Errorf("%w: pending continuations must belong to root run %q", transcript.ErrIdentityConflict, root.RunID)
		}
		return nil
	})
}

func (s *InterruptStore) Get(ctx context.Context, rootID identity.RunID) (runs.Pending, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (runs.Pending, bool, error) {
		if err := validateResource("read interrupt", rootID); err != nil {
			return runs.Pending{}, false, err
		}
		return optionalPending(s.db.connection(ctx).QueryRowContext(ctx, `SELECT pending,version FROM interrupts WHERE root_run_id = ?`, rootID))
	})
}

// Deleting by version consumes exactly the request set prepared under
// Run admission, just as accepting its answers does.
func (s *InterruptStore) Consume(ctx context.Context, expected runs.Pending) (bool, error) {
	return scopedValue(ctx, s.db.write, func(ctx context.Context) (bool, error) {
		result, err := s.db.connection(ctx).ExecContext(ctx,
			"DELETE FROM interrupts WHERE root_run_id=? AND version=?", expected.Root().RunID, expected.Version())
		if err != nil {
			return false, err
		}
		return rowsAffected(result)
	})
}

func optionalPending(row scanRow) (runs.Pending, bool, error) {
	value, err := scanPending(row)
	if errors.Is(err, sql.ErrNoRows) {
		return runs.Pending{}, false, nil
	}
	return value, err == nil, err
}

func scanPending(row scanRow) (runs.Pending, error) {
	var record runs.PendingRecord
	if err := row.Scan(pendingSet.Into(&record), &record.Version); err != nil {
		return runs.Pending{}, fmt.Errorf("persistence: read pending: %w", err)
	}
	return runs.NewPending(record)
}

func (s *InterruptStore) RequestSources(ctx context.Context, ids []identity.RunID) ([]sessions.RequestSource, error) {
	keys, err := idList(ids)
	if err != nil {
		return nil, err
	}
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]sessions.RequestSource, error) {
		sources := make([]sessions.RequestSource, 0, len(ids))
		err := s.db.eachRow(ctx, `SELECT `+runColumns+`, s.history_id, COALESCE(s.workspace_id,''),
            CASE WHEN r.run_id=i.root_run_id THEN i.pending END, COALESCE(i.version,'')
		FROM runs r JOIN sessions s ON s.id=r.session_id `+runReadJoins+`
		WHERE r.run_id IN (SELECT value FROM json_each(?))`, []any{keys}, func(row scanRow) error {
			var source sessions.RequestSource
			var record *runs.PendingRecord
			var version string
			root, err := scanRunRow(row, requirePendingSet, &source.HistoryID, &source.WorkspaceID, pendingSet.OrNull().Into(&record), &version)
			if err != nil {
				return err
			}
			source.Root = root
			if record != nil {
				record.Version = version
				pending, err := runs.NewPending(*record)
				if err != nil {
					return err
				}
				source.Pending = &pending
			}
			sources = append(sources, source)
			return nil
		})
		return sources, err
	})
}

func (s *InterruptStore) RequestIndex(ctx context.Context, filter sessions.RequestFilter, after *sessions.RequestPosition, limit int) ([]sessions.RequestPosition, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]sessions.RequestPosition, error) {
		query := `SELECT i.root_run_id,h.item_id,h.occurred_at FROM interrupts i
        JOIN json_each(i.pending,'$.interrupts') p
        JOIN history_items h ON h.item_id = (p.value ->> 'itemId')`
		var conditions []string
		var args []any
		if !filter.SessionID.IsZero() {
			// Only the active root can own prompts. Filtering by history_items.session_id
			// makes SQLite expand pending sets once per history item.
			conditions = append(conditions, `i.root_run_id=(SELECT run_id FROM (`+activeRoots+`) WHERE session_id=?)`)
			args = append(args, filter.SessionID)
		}
		if !filter.RootRunID.IsZero() {
			conditions = append(conditions, "i.root_run_id=?")
			args = append(args, filter.RootRunID)
		}
		if filter.Through > 0 {
			conditions = append(conditions, "h.seq<=?")
			args = append(args, filter.Through)
		}
		if !filter.ItemID.IsZero() {
			conditions = append(conditions, "h.item_id=?")
			args = append(args, filter.ItemID)
		}
		if filter.Kind != "" {
			conditions = append(conditions, `(CASE
                WHEN (p.value -> 'approval') IS NOT NULL THEN 'approval'
                WHEN (h.payload -> '$.question.review') IS NOT NULL THEN 'planReview'
                ELSE 'question' END)=?`)
			args = append(args, filter.Kind)
		}
		if after != nil {
			conditions = append(conditions, "(h.occurred_at,h.item_id)>(?,?)")
			args = append(args, after.CreatedAt.UnixNano(), after.ItemID)
		}
		if len(conditions) > 0 {
			query += " WHERE " + strings.Join(conditions, " AND ")
		}
		query += " ORDER BY h.occurred_at,h.item_id LIMIT ?"
		rows, err := s.db.connection(ctx).QueryContext(ctx, query, append(args, limit)...)
		if err != nil {
			return nil, fmt.Errorf("persistence: read pending request positions: %w", err)
		}
		defer rows.Close()
		var results []sessions.RequestPosition
		for rows.Next() {
			var result sessions.RequestPosition
			var stamp int64
			if err := rows.Scan(&result.RootRunID, &result.ItemID, &stamp); err != nil {
				return nil, err
			}
			result.CreatedAt = time.Unix(0, stamp).UTC()
			results = append(results, result)
		}
		return results, rows.Err()
	})
}

func (s *InterruptStore) SavePreview(ctx context.Context, value runs.ApprovalPreview, now time.Time) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		db := s.db.connection(ctx)
		if _, err := db.ExecContext(ctx, `DELETE FROM request_previews WHERE expires_at<=?`, now.UnixNano()); err != nil {
			return err
		}
		result, err := db.ExecContext(ctx, `INSERT INTO request_previews(id,root_run_id,item_id,expires_at,proposal)
            SELECT ?,root_run_id,?,?,? FROM interrupts WHERE root_run_id=? AND version=?`,
			value.ID, value.ItemID, value.ExpiresAt.UnixNano(), previewedProposal.Of(value), value.RootRunID, value.SetVersion)
		if err != nil {
			return fmt.Errorf("persistence: store approval preview: %w", err)
		}
		saved, err := rowsAffected(result)
		if err != nil {
			return err
		}
		if !saved {
			return runs.ErrInterruptNotOpen
		}
		return nil
	})
}

func (s *InterruptStore) Preview(ctx context.Context, id string) (runs.ApprovalPreview, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (runs.ApprovalPreview, bool, error) {
		var value runs.ApprovalPreview
		var expires int64
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT proposal,root_run_id,item_id,expires_at FROM request_previews WHERE id=?`, id).
			Scan(previewedProposal.Into(&value), &value.RootRunID, &value.ItemID, &expires)
		if errors.Is(err, sql.ErrNoRows) {
			return runs.ApprovalPreview{}, false, nil
		}
		if err != nil {
			return runs.ApprovalPreview{}, false, err
		}
		value.ID = id
		value.ExpiresAt = time.Unix(0, expires).UTC()
		return value, true, nil
	})
}

func (s *InterruptStore) Accept(ctx context.Context, acceptance runs.ResumeAcceptance) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		if !acceptance.ValidAt(time.Now()) {
			return runs.ErrPreviewExpired
		}
		pending := acceptance.Pending()
		db := s.db.connection(ctx)
		for _, change := range acceptance.ItemReplacements() {
			if q, ok := change.State().Question(); ok && q.Review != nil {
				var current bool
				err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM session_plans p JOIN sessions s ON p.session_id=s.id
                    WHERE p.session_id=? AND p.revision=? AND s.plan_only=1)`, acceptance.SessionID(), q.Review.Proposal.Revision).Scan(&current)
				if err != nil {
					return err
				}
				if !current {
					return runs.ErrProposalChanged
				}
			}
		}
		result, err := db.ExecContext(ctx, `DELETE FROM interrupts WHERE root_run_id=? AND version=? AND EXISTS(
            SELECT 1 FROM runs r JOIN sessions s ON s.id=r.session_id
            WHERE r.run_id=interrupts.root_run_id AND s.id=? AND s.history_id=?)`, pending.Root().RunID, pending.Version(), acceptance.SessionID(), acceptance.HistoryID())
		if err != nil {
			return err
		}
		accepted, err := rowsAffected(result)
		if err != nil {
			return err
		}
		if !accepted {
			return runs.ErrAnswerSetChanged
		}
		return nil
	})
}

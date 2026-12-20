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
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type InterruptStore struct{ db *database }

func newInterruptStore(db *database) *InterruptStore {
	return &InterruptStore{db: db}
}

func (s *InterruptStore) Open(ctx context.Context, pending runs.Pending) error {
	if err := pending.Validate(); err != nil {
		return err
	}
	encoded, err := encodeStoredJSON(pending)
	if err != nil {
		return fmt.Errorf("sqlite: encode Pending: %w", err)
	}
	root := pending.Root()
	return s.db.write(ctx, func(ctx context.Context) error {
		db := s.db.connection(ctx)
		var foreign sql.NullString
		err := db.QueryRowContext(ctx, `SELECT (
			SELECT c.value ->> 'runId' FROM json_each(?2, '$.continuations') AS c
			WHERE NOT EXISTS (
				SELECT 1 FROM runs AS member WHERE member.run_id = (c.value ->> 'runId')
				  AND member.session_id = root.session_id
				  AND (member.run_id = root.run_id OR member.root_run_id = root.run_id)
			) LIMIT 1
		) FROM runs AS root WHERE root.run_id = ?1 AND root.root_run_id = ''`, root.RunID, string(encoded)).Scan(&foreign)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: Pending root Run %q is not a root Run", transcript.ErrIdentityConflict, root.RunID)
		}
		if err != nil {
			return fmt.Errorf("sqlite: inspect Pending tree: %w", err)
		}
		if foreign.Valid {
			return fmt.Errorf("%w: Pending continuation %q is not a Run of its tree", transcript.ErrIdentityConflict, foreign.String)
		}
		_, err = db.ExecContext(ctx, `INSERT INTO interrupts(pending) VALUES (?)`, string(encoded))
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: Pending root Run %q or executor root %q is already claimed", transcript.ErrIdentityConflict, root.RunID, root.MemberID)
		}
		if err != nil {
			return fmt.Errorf("sqlite: open interrupt: %w", err)
		}
		return nil
	})
}

func (s *InterruptStore) List(ctx context.Context, sessionID identity.SessionID) ([]runs.Pending, error) {
	if err := validateResource("list interrupts", sessionID); err != nil {
		return nil, err
	}
	return s.ListPage(ctx, sessionID, identity.RunID{}, nil, 0)
}

func (s *InterruptStore) ListOpen(ctx context.Context) ([]runs.Pending, error) {
	return s.ListPage(ctx, identity.SessionID{}, identity.RunID{}, nil, 0)
}

func (s *InterruptStore) ListPage(ctx context.Context, sessionID identity.SessionID, rootRunID identity.RunID, after *rundomain.PageAnchor, limit int) ([]runs.Pending, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]runs.Pending, error) {
		query := `SELECT pending,version FROM interrupts`
		var conditions []string
		var args []any
		if !sessionID.IsZero() {
			conditions = append(conditions, `EXISTS (SELECT 1 FROM runs WHERE run_id = interrupts.root_run_id AND session_id = ?)`)
			args = append(args, sessionID)
		}
		if !rootRunID.IsZero() {
			conditions = append(conditions, `root_run_id = ?`)
			args = append(args, rootRunID)
		}
		if after != nil {
			// Dropping the UTC suffix orders shorter RFC3339 fractions before their extensions.
			conditions = append(conditions, `(created_at, root_run_id) > (rtrim(?, 'Z'), ?)`)
			args = append(args, after.CreatedAt().UTC().Format(time.RFC3339Nano), after.RunID())
		}
		if len(conditions) > 0 {
			query += ` WHERE ` + strings.Join(conditions, ` AND `)
		}
		query += ` ORDER BY created_at, root_run_id`
		if limit > 0 {
			query += ` LIMIT ?`
			args = append(args, limit)
		}
		rows, err := s.db.connection(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("sqlite: list interrupts: %w", err)
		}
		defer rows.Close()
		var values []runs.Pending
		for rows.Next() {
			value, err := scanPending(rows)
			if err != nil {
				return nil, err
			}
			values = append(values, value)
		}
		return values, rows.Err()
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

// Decoding inside DELETE ... RETURNING keeps an unreadable claim available for recovery.
func (s *InterruptStore) Consume(ctx context.Context, rootID identity.RunID) (runs.Pending, bool, error) {
	return scopedPair(ctx, s.db.write, func(ctx context.Context) (runs.Pending, bool, error) {
		if err := validateResource("consume interrupt", rootID); err != nil {
			return runs.Pending{}, false, err
		}
		return optionalPending(s.db.connection(ctx).QueryRowContext(ctx, `DELETE FROM interrupts WHERE root_run_id = ? RETURNING pending,version`, rootID))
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
	var data []byte
	var version string
	if err := row.Scan(&data, &version); err != nil {
		return runs.Pending{}, fmt.Errorf("sqlite: read Pending: %w", err)
	}
	var pending runs.Pending
	if err := decodeStoredJSON(data, &pending); err != nil {
		return runs.Pending{}, fmt.Errorf("sqlite: decode Pending: %w", err)
	}
	pending.Version = version
	if err := pending.Validate(); err != nil {
		return runs.Pending{}, fmt.Errorf("sqlite: read Pending: %w", err)
	}
	return pending, nil
}

func (s *InterruptStore) Delete(ctx context.Context, runID identity.RunID) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		if err := validateResource("delete interrupt", runID); err != nil {
			return err
		}
		if _, err := s.db.connection(ctx).ExecContext(ctx, `DELETE FROM interrupts WHERE root_run_id = ?`, runID); err != nil {
			return fmt.Errorf("sqlite: delete interrupt: %w", err)
		}
		return nil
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
			conditions = append(conditions, "h.session_id=?")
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
			return nil, fmt.Errorf("sqlite: read pending request positions: %w", err)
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
	data, err := encodeStoredJSON(value)
	if err != nil {
		return err
	}
	return s.db.write(ctx, func(tx context.Context) error {
		db := s.db.connection(tx)
		if _, err := db.ExecContext(tx, `DELETE FROM request_previews WHERE expires_at<=?`, now.UnixNano()); err != nil {
			return err
		}
		result, err := db.ExecContext(tx, `INSERT INTO request_previews(id,root_run_id,item_id,expires_at,proposal)
            SELECT ?,root_run_id,?,?,? FROM interrupts WHERE root_run_id=? AND version=?`,
			value.ID, value.ItemID, value.ExpiresAt.UnixNano(), string(data), value.RootRunID, value.SetVersion)
		if err != nil {
			return fmt.Errorf("sqlite: store approval preview: %w", err)
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count == 0 {
			return runs.ErrInterruptNotOpen
		}
		return nil
	})
}

func (s *InterruptStore) Preview(ctx context.Context, id string) (runs.ApprovalPreview, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (runs.ApprovalPreview, bool, error) {
		var value runs.ApprovalPreview
		var data []byte
		var expires int64
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT root_run_id,item_id,expires_at,proposal FROM request_previews WHERE id=?`, id).Scan(&value.RootRunID, &value.ItemID, &expires, &data)
		if errors.Is(err, sql.ErrNoRows) {
			return runs.ApprovalPreview{}, false, nil
		}
		if err != nil {
			return runs.ApprovalPreview{}, false, err
		}
		if err := decodeStoredJSON(data, &value); err != nil {
			return runs.ApprovalPreview{}, false, err
		}
		value.ID = id
		value.ExpiresAt = time.Unix(0, expires).UTC()
		return value, true, nil
	})
}

func (s *InterruptStore) Accept(ctx context.Context, acceptance runs.ResumeAcceptance) error {
	return s.db.write(ctx, func(tx context.Context) error {
		if !acceptance.ValidAt(time.Now()) {
			return runs.ErrPreviewExpired
		}
		pending := acceptance.Pending()
		db := s.db.connection(tx)
		for _, change := range acceptance.ItemReplacements() {
			if q, ok := change.State().Question(); ok && q.Review != nil {
				var current bool
				err := db.QueryRowContext(tx, `SELECT EXISTS(SELECT 1 FROM session_plans p JOIN sessions s ON p.session_id=s.id
                    WHERE p.session_id=? AND p.revision=? AND s.plan_only=1)`, acceptance.SessionID(), q.Review.Proposal.Revision).Scan(&current)
				if err != nil {
					return err
				}
				if !current {
					return runs.ErrProposalChanged
				}
			}
		}
		result, err := db.ExecContext(tx, `DELETE FROM interrupts WHERE root_run_id=? AND version=? AND EXISTS(
            SELECT 1 FROM runs r JOIN sessions s ON s.id=r.session_id
            WHERE r.run_id=interrupts.root_run_id AND s.id=? AND s.history_id=?)`, pending.Root().RunID, pending.Version, acceptance.SessionID(), acceptance.HistoryID())
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return runs.ErrAnswerSetChanged
		}
		return nil
	})
}

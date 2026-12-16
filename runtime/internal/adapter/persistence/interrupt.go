package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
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
		query := `SELECT pending FROM interrupts`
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
		return optionalPending(s.db.connection(ctx).QueryRowContext(ctx, `SELECT pending FROM interrupts WHERE root_run_id = ?`, rootID))
	})
}

// Decoding inside DELETE ... RETURNING keeps an unreadable claim available for recovery.
func (s *InterruptStore) Consume(ctx context.Context, rootID identity.RunID) (runs.Pending, bool, error) {
	return scopedPair(ctx, s.db.write, func(ctx context.Context) (runs.Pending, bool, error) {
		if err := validateResource("consume interrupt", rootID); err != nil {
			return runs.Pending{}, false, err
		}
		return optionalPending(s.db.connection(ctx).QueryRowContext(ctx, `DELETE FROM interrupts WHERE root_run_id = ? RETURNING pending`, rootID))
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
	if err := row.Scan(&data); err != nil {
		return runs.Pending{}, fmt.Errorf("sqlite: read Pending: %w", err)
	}
	var pending runs.Pending
	if err := decodeStoredJSON(data, &pending); err != nil {
		return runs.Pending{}, fmt.Errorf("sqlite: decode Pending: %w", err)
	}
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

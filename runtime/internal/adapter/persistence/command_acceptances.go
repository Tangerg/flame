package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

type commandAcceptanceStore struct{ db *database }

func newCommandAcceptanceStore(db *database) *commandAcceptanceStore {
	return &commandAcceptanceStore{db: db}
}

func (s *commandAcceptanceStore) Save(ctx context.Context, acceptance runs.CommandAcceptance) error {
	if err := acceptance.Validate(); err != nil {
		return err
	}
	return s.db.write(ctx, func(ctx context.Context) error {
		switch acceptance.Operation {
		case runs.CommandSteerInput:
			return errors.New("persistence: steer requires its admitted input")
		case runs.CommandCancellation:
			if recorded, err := s.admit(ctx, acceptance); err != nil || recorded {
				return err
			}
		}
		_, err := s.insert(ctx, acceptance)
		return err
	})
}

func (s *commandAcceptanceStore) SaveSteer(ctx context.Context, steer runs.PreparedSteer) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		acceptance := steer.Acceptance()
		if recorded, err := s.admit(ctx, acceptance); err != nil || recorded {
			return err
		}
		at, err := s.insert(ctx, acceptance)
		if err != nil {
			return err
		}
		return s.db.insertInput(ctx, acceptance.SessionID, sessions.InputRecord{
			ItemID: acceptance.UserItemID, RootRunID: acceptance.RunID, AcceptedAt: at,
			Body: transcript.UserMessageBody{Origin: transcript.UserInputSteer, Content: steer.InputView()},
		})
	})
}

func (s *commandAcceptanceStore) insert(ctx context.Context, a runs.CommandAcceptance) (time.Time, error) {
	at := time.Now().UTC().Truncate(time.Millisecond)
	reason := sql.NullString{String: a.CancelReason, Valid: a.Operation == runs.CommandCancellation}
	_, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO idempotency_records(
		key, kind, fingerprint, operation, session_id, run_id, segment_id, user_item_id, material_run_id, cancel_reason, method, request_id, decided_at, admitted_history_id
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, (SELECT history_id FROM sessions WHERE id=?))`,
		a.Key, idempotencyRunAcceptance, a.Fingerprint, a.Operation, a.SessionID, a.RunID, a.SegmentID,
		a.UserItemID, a.RunID, reason, a.RequestID, at.UnixMilli(), a.SessionID)
	if err != nil {
		return time.Time{}, fmt.Errorf("persistence: record command acceptance: %w", err)
	}
	return at, nil
}

// Runs inside the recording write: the use case read the Run earlier, but only
// this transaction can see the Run the acceptance commits to.
func (s *commandAcceptanceStore) admit(ctx context.Context, acceptance runs.CommandAcceptance) (recorded bool, err error) {
	record, err := s.Lookup(ctx, acceptance.Key)
	if err != nil {
		return false, err
	}
	if record.Foreign() {
		return false, runs.ErrCommandKeyConflict
	}
	if original, found := record.Accepted(); found {
		if !original.Equal(acceptance) {
			return false, runs.ErrCommandKeyConflict
		}
		return true, nil
	}
	current, found, err := newRunStore(s.db).Run(ctx, acceptance.RunID)
	if err != nil {
		return false, err
	}
	if !found || current.SessionID() != acceptance.SessionID {
		return false, runs.ErrNotFound
	}
	if acceptance.Operation == runs.CommandCancellation {
		return false, nil
	}
	return false, runs.RequireRunningSegment(current, acceptance.SegmentID)
}

func (s *commandAcceptanceStore) PendingCancellations(ctx context.Context) ([]runs.CommandAcceptance, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]runs.CommandAcceptance, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT `+commandAcceptanceColumns+` FROM idempotency_records
			WHERE operation = ? AND material_run_id IN (SELECT run_id FROM runs WHERE state <> ?) ORDER BY rowid`,
			string(runs.CommandCancellation), string(run.Finished))
		if err != nil {
			return nil, fmt.Errorf("persistence: list pending cancellations: %w", err)
		}
		defer rows.Close()
		var pending []runs.CommandAcceptance
		for rows.Next() {
			record, err := scanCommandAcceptance(rows)
			if err != nil {
				return nil, fmt.Errorf("persistence: read pending cancellation: %w", err)
			}
			acceptance, _ := record.Accepted()
			pending = append(pending, acceptance)
		}
		return pending, rows.Err()
	})
}

const commandAcceptanceColumns = `kind, key, fingerprint, request_id, operation, session_id, run_id, segment_id, user_item_id, cancel_reason`

func (s *commandAcceptanceStore) Lookup(ctx context.Context, key string) (runs.CommandAcceptanceRecord, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (runs.CommandAcceptanceRecord, error) {
		row := s.db.connection(ctx).QueryRowContext(ctx, `SELECT `+commandAcceptanceColumns+` FROM idempotency_records WHERE key=?`, key)
		record, err := scanCommandAcceptance(row)
		if errors.Is(err, sql.ErrNoRows) {
			return runs.CommandAcceptanceRecord{}, nil
		}
		if err != nil {
			return runs.CommandAcceptanceRecord{}, fmt.Errorf("persistence: look up command acceptance: %w", err)
		}
		return record, nil
	})
}

func scanCommandAcceptance(row scanRow) (runs.CommandAcceptanceRecord, error) {
	var (
		kind       string
		operation  sql.NullString
		acceptance runs.CommandAcceptance
		reason     sql.NullString
	)
	if err := row.Scan(&kind, &acceptance.Key, &acceptance.Fingerprint, &acceptance.RequestID, &operation, &acceptance.SessionID,
		&acceptance.RunID, &acceptance.SegmentID, &acceptance.UserItemID, &reason); err != nil {
		return runs.CommandAcceptanceRecord{}, err
	}
	if kind != idempotencyRunAcceptance {
		return runs.OccupiedCommandKey(), nil
	}
	acceptance.Operation = runs.CommandOperation(operation.String)
	acceptance.CancelReason = reason.String
	if err := acceptance.Validate(); err != nil {
		return runs.CommandAcceptanceRecord{}, fmt.Errorf("decode command acceptance: %w", err)
	}
	return runs.RecordedCommandAcceptance(acceptance), nil
}

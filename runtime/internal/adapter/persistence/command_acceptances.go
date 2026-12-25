package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence/transcriptjson"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

type commandAcceptanceStore struct{ db *database }

func newCommandAcceptanceStore(db *database) *commandAcceptanceStore {
	return &commandAcceptanceStore{db: db}
}

func (s *commandAcceptanceStore) Save(ctx context.Context, acceptance runs.CommandAcceptance) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		if err := acceptance.Validate(); err != nil {
			return err
		}
		var (
			steerInput   []byte
			cancelReason sql.NullString
		)
		switch acceptance.Operation {
		case runs.CommandSteerInput:
			recorded, err := s.admit(ctx, acceptance)
			if err != nil || recorded {
				return err
			}
			input, err := transcriptjson.CaptureInput(acceptance.SteerInput)
			if err != nil {
				return err
			}
			if steerInput, err = encodeStoredJSON(input); err != nil {
				return err
			}
		case runs.CommandCancellation:
			recorded, err := s.admit(ctx, acceptance)
			if err != nil || recorded {
				return err
			}
			cancelReason = sql.NullString{String: acceptance.CancelReason, Valid: true}
		}
		now := time.Now().UTC().Truncate(time.Millisecond)
		_, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO idempotency_records(
			key, kind, fingerprint, operation, session_id, run_id, segment_id, user_item_id, material_run_id, steer_input, cancel_reason, method, request_id, decided_at,admitted_history_id
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, (SELECT history_id FROM sessions WHERE id=?))`, acceptance.Key, idempotencyRunAcceptance, acceptance.Fingerprint, string(acceptance.Operation), acceptance.SessionID, acceptance.RunID, acceptance.SegmentID, acceptance.UserItemID, acceptance.RunID, steerInput, cancelReason, "", acceptance.RequestID, now.UnixMilli(), acceptance.SessionID)
		if err != nil {
			return fmt.Errorf("sqlite: record command acceptance: %w", err)
		}
		if acceptance.Operation == runs.CommandSteerInput {
			return s.db.indexInput(ctx, acceptance.SessionID, acceptance.RunID, acceptance.UserItemID, transcript.UserInputSteer, now, acceptance.Key)
		}
		return nil
	})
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
		return false, runs.ErrRunNotFound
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
			string(runs.CommandCancellation), string(rundomain.Finished))
		if err != nil {
			return nil, fmt.Errorf("sqlite: list pending cancellations: %w", err)
		}
		defer rows.Close()
		var pending []runs.CommandAcceptance
		for rows.Next() {
			record, err := scanCommandAcceptance(rows)
			if err != nil {
				return nil, fmt.Errorf("sqlite: read pending cancellation: %w", err)
			}
			acceptance, _ := record.Accepted()
			pending = append(pending, acceptance)
		}
		return pending, rows.Err()
	})
}

const commandAcceptanceColumns = `kind, key, fingerprint, request_id, operation, session_id, run_id, segment_id, user_item_id, material_run_id, steer_input, cancel_reason`

func (s *commandAcceptanceStore) Lookup(ctx context.Context, key string) (runs.CommandAcceptanceRecord, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (runs.CommandAcceptanceRecord, error) {
		row := s.db.connection(ctx).QueryRowContext(ctx, `SELECT `+commandAcceptanceColumns+` FROM idempotency_records WHERE key=?`, key)
		record, err := scanCommandAcceptance(row)
		if errors.Is(err, sql.ErrNoRows) {
			return runs.CommandAcceptanceRecord{}, nil
		}
		if err != nil {
			return runs.CommandAcceptanceRecord{}, fmt.Errorf("sqlite: look up command acceptance: %w", err)
		}
		return record, nil
	})
}

func scanCommandAcceptance(row scanRow) (runs.CommandAcceptanceRecord, error) {
	var (
		kind        string
		operation   sql.NullString
		acceptance  runs.CommandAcceptance
		materialRun identity.RunID
		steerInput  []byte
		reason      sql.NullString
	)
	if err := row.Scan(&kind, &acceptance.Key, &acceptance.Fingerprint, &acceptance.RequestID, &operation, &acceptance.SessionID,
		&acceptance.RunID, &acceptance.SegmentID, &acceptance.UserItemID, &materialRun, &steerInput, &reason); err != nil {
		return runs.CommandAcceptanceRecord{}, err
	}
	if kind != idempotencyRunAcceptance {
		return runs.OccupiedCommandKey(), nil
	}
	acceptance.Operation = runs.CommandOperation(operation.String)
	acceptance.CancelReason = reason.String
	if len(steerInput) > 0 {
		var input transcriptjson.Input
		if err := decodeStoredJSON(steerInput, &input); err != nil {
			return runs.CommandAcceptanceRecord{}, err
		}
		acceptance.SteerInput = input.Blocks()
	}
	if err := acceptance.Validate(); err != nil {
		return runs.CommandAcceptanceRecord{}, fmt.Errorf("sqlite: decode command acceptance: %w", err)
	}
	return runs.RecordedCommandAcceptance(acceptance, !materialRun.IsZero()), nil
}

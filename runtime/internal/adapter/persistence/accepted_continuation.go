package persistence

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type acceptedContinuationStore struct{ db *database }

func newAcceptedContinuationStore(db *database) *acceptedContinuationStore {
	return &acceptedContinuationStore{db: db}
}

type acceptedContinuationRecord struct {
	SessionID     identity.SessionID
	Pending       runs.Pending
	Segments      []runs.AcceptedSegment
	InputItemID   identity.ItemID
	CanceledRunID identity.RunID
}

func (s *acceptedContinuationStore) saveContinuation(ctx context.Context, record acceptedContinuationRecord) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		payload, err := encodeStoredJSON(record.Pending)
		if err != nil {
			return fmt.Errorf("sqlite: encode accepted continuation: %w", err)
		}
		segments, err := encodeStoredJSON(record.Segments)
		if err != nil {
			return err
		}
		_, err = s.db.connection(ctx).ExecContext(ctx, `INSERT INTO accepted_continuations
		  (session_id, pending, segments, input_item_id, canceled_run_id)
		  VALUES (?, ?, ?, ?, NULLIF(?, ''))`,
			record.SessionID, string(payload), string(segments), record.InputItemID, record.CanceledRunID)
		if err != nil {
			return fmt.Errorf("sqlite: put accepted continuation: %w", err)
		}
		return nil
	})
}

func (s *acceptedContinuationStore) Delete(ctx context.Context, rootRunID identity.RunID) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		_, err := s.db.connection(ctx).ExecContext(ctx, `DELETE FROM accepted_continuations WHERE root_run_id = ?`, rootRunID)
		if err != nil {
			return fmt.Errorf("sqlite: delete accepted continuation: %w", err)
		}
		return nil
	})
}

func (s *acceptedContinuationStore) DeleteSubtreeCancellation(ctx context.Context, rootRunID, targetRunID identity.RunID) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		_, err := s.db.connection(ctx).ExecContext(ctx, `DELETE FROM accepted_continuations WHERE root_run_id = ? AND canceled_run_id = ?`, rootRunID, targetRunID)
		if err != nil {
			return fmt.Errorf("sqlite: retire accepted cancellation: %w", err)
		}
		return nil
	})
}

func (s *acceptedContinuationStore) continuationRecords(ctx context.Context, filter string, args ...any) ([]acceptedContinuationRecord, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]acceptedContinuationRecord, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT session_id, pending, segments, input_item_id,
		  COALESCE(canceled_run_id, '') FROM accepted_continuations `+filter+` ORDER BY root_run_id`, args...)
		if err != nil {
			return nil, fmt.Errorf("sqlite: list accepted continuations: %w", err)
		}
		defer rows.Close()
		var records []acceptedContinuationRecord
		for rows.Next() {
			var record acceptedContinuationRecord
			var payload, segments []byte
			if err := rows.Scan(&record.SessionID, &payload, &segments, &record.InputItemID, &record.CanceledRunID); err != nil {
				return nil, fmt.Errorf("sqlite: scan accepted continuation: %w", err)
			}
			if err := decodeStoredJSON(payload, &record.Pending); err != nil {
				return nil, fmt.Errorf("sqlite: decode accepted continuation: %w", err)
			}
			if err := decodeStoredJSON(segments, &record.Segments); err != nil {
				return nil, err
			}
			records = append(records, record)
		}
		return records, rows.Err()
	})
}

func (s *acceptedContinuationStore) Put(ctx context.Context, accepted runs.AcceptedContinuation) error {
	if err := accepted.Validate(); err != nil {
		return err
	}
	record := acceptedContinuationRecord{
		SessionID:   accepted.SessionID,
		Pending:     accepted.Pending,
		InputItemID: accepted.InputItemID,
		Segments:    accepted.Segments,
	}
	return s.saveContinuation(ctx, record)
}

const resumeContinuationFilter = `WHERE canceled_run_id IS NULL`

func (s *acceptedContinuationStore) List(ctx context.Context) ([]runs.AcceptedContinuation, error) {
	return s.resumeContinuations(ctx, resumeContinuationFilter)
}

func (s *acceptedContinuationStore) Find(ctx context.Context, rootRunID identity.RunID) (runs.AcceptedContinuation, bool, error) {
	values, err := s.resumeContinuations(ctx, resumeContinuationFilter+` AND root_run_id = ?`, rootRunID)
	if err != nil || len(values) == 0 {
		return runs.AcceptedContinuation{}, false, err
	}
	return values[0], true, nil
}

func (s *acceptedContinuationStore) resumeContinuations(ctx context.Context, filter string, args ...any) ([]runs.AcceptedContinuation, error) {
	records, err := s.continuationRecords(ctx, filter, args...)
	if err != nil {
		return nil, err
	}
	values := make([]runs.AcceptedContinuation, 0, len(records))
	for _, record := range records {
		value := runs.AcceptedContinuation{
			SessionID: record.SessionID, Pending: record.Pending, InputItemID: record.InputItemID,
			Segments: record.Segments,
		}
		if err := value.Validate(); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

func (s *acceptedContinuationStore) PutSubtreeCancellation(ctx context.Context, accepted runs.AcceptedSubtreeCancellation) error {
	if err := accepted.Validate(); err != nil {
		return err
	}
	return s.saveContinuation(ctx, acceptedContinuationRecord{
		SessionID: accepted.SessionID, Pending: accepted.Pending,
		Segments: accepted.Segments, CanceledRunID: accepted.TargetRunID,
	})
}

func (s *acceptedContinuationStore) ListSubtreeCancellations(ctx context.Context) ([]runs.AcceptedSubtreeCancellation, error) {
	return s.subtreeCancellations(ctx, `WHERE canceled_run_id IS NOT NULL`)
}

func (s *acceptedContinuationStore) SubtreeCancellations(ctx context.Context, rootRunID identity.RunID) ([]runs.AcceptedSubtreeCancellation, error) {
	return s.subtreeCancellations(ctx, `WHERE canceled_run_id IS NOT NULL AND root_run_id = ?`, rootRunID)
}

func (s *acceptedContinuationStore) subtreeCancellations(ctx context.Context, filter string, args ...any) ([]runs.AcceptedSubtreeCancellation, error) {
	records, err := s.continuationRecords(ctx, filter, args...)
	if err != nil {
		return nil, err
	}
	values := make([]runs.AcceptedSubtreeCancellation, 0, len(records))
	for _, record := range records {
		value := runs.AcceptedSubtreeCancellation{
			SessionID: record.SessionID, Pending: record.Pending, TargetRunID: record.CanceledRunID,
			Segments: record.Segments,
		}
		if err := value.Validate(); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

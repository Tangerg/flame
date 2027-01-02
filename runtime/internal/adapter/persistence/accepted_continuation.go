package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/sqljson"
)

var acceptedSegments = sqljson.New[[]runs.AcceptedSegment]("segments")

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
		_, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO accepted_continuations
		  (session_id, pending, segments, input_item_id, canceled_run_id)
		  VALUES (?, ?, ?, ?, NULLIF(?, ''))`,
			record.SessionID, pendingSet.Of(record.Pending.RecordView()), acceptedSegments.Of(record.Segments), record.InputItemID, record.CanceledRunID)
		if err != nil {
			return fmt.Errorf("persistence: put accepted continuation: %w", err)
		}
		return nil
	})
}

func (s *acceptedContinuationStore) Delete(ctx context.Context, rootRunID identity.RunID) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		return s.db.retireAcceptedContinuation(ctx, rootRunID)
	})
}

func (db *database) retireAcceptedContinuation(ctx context.Context, rootRunID identity.RunID) error {
	_, err := db.connection(ctx).ExecContext(ctx, `DELETE FROM accepted_continuations WHERE root_run_id = ?`, rootRunID)
	if err != nil {
		return fmt.Errorf("persistence: retire accepted continuation: %w", err)
	}
	return nil
}

func (s *acceptedContinuationStore) DeleteSubtreeCancellation(ctx context.Context, rootRunID, targetRunID identity.RunID) error {
	return s.db.write(ctx, func(ctx context.Context) error {
		_, err := s.db.connection(ctx).ExecContext(ctx, `DELETE FROM accepted_continuations WHERE root_run_id = ? AND canceled_run_id = ?`, rootRunID, targetRunID)
		if err != nil {
			return fmt.Errorf("persistence: retire accepted cancellation: %w", err)
		}
		return nil
	})
}

const (
	resumeFilter       = `canceled_run_id IS NULL`
	cancellationFilter = `canceled_run_id IS NOT NULL`
)

func (s *acceptedContinuationStore) ListRoots(ctx context.Context) ([]runs.ExecutionRoot, error) {
	return s.roots(ctx, resumeFilter)
}

func (s *acceptedContinuationStore) ListSubtreeCancellationRoots(ctx context.Context) ([]runs.ExecutionRoot, error) {
	return s.roots(ctx, cancellationFilter)
}

func (s *acceptedContinuationStore) roots(ctx context.Context, filter string) ([]runs.ExecutionRoot, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]runs.ExecutionRoot, error) {
		var roots []runs.ExecutionRoot
		err := s.db.eachRow(ctx, `SELECT session_id, root_run_id FROM accepted_continuations WHERE `+filter+` ORDER BY root_run_id`, nil, func(row scanRow) error {
			var root runs.ExecutionRoot
			if err := row.Scan(&root.SessionID, &root.RunID); err != nil {
				return err
			}
			roots = append(roots, root)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("persistence: list accepted roots: %w", err)
		}
		return roots, nil
	})
}

func (s *acceptedContinuationStore) find(ctx context.Context, rootRunID identity.RunID, filter string) (acceptedContinuationRecord, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (acceptedContinuationRecord, bool, error) {
		var record acceptedContinuationRecord
		var pending runs.PendingRecord
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT session_id, pending, segments, input_item_id,
		  COALESCE(canceled_run_id, '') FROM accepted_continuations WHERE root_run_id = ? AND `+filter, rootRunID).
			Scan(&record.SessionID, pendingSet.Into(&pending), acceptedSegments.Into(&record.Segments),
				&record.InputItemID, &record.CanceledRunID)
		if errors.Is(err, sql.ErrNoRows) {
			return acceptedContinuationRecord{}, false, nil
		}
		if err != nil {
			return acceptedContinuationRecord{}, false, fmt.Errorf("persistence: read accepted continuation: %w", err)
		}
		record.Pending, err = runs.NewPending(pending)
		if err != nil {
			return acceptedContinuationRecord{}, false, fmt.Errorf("persistence: accepted continuation: %w", err)
		}
		return record, true, nil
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

func (s *acceptedContinuationStore) Find(ctx context.Context, rootRunID identity.RunID) (runs.AcceptedContinuation, bool, error) {
	record, found, err := s.find(ctx, rootRunID, resumeFilter)
	if err != nil || !found {
		return runs.AcceptedContinuation{}, false, err
	}
	value := runs.AcceptedContinuation{
		SessionID: record.SessionID, Pending: record.Pending, InputItemID: record.InputItemID,
		Segments: record.Segments,
	}
	if err := value.Validate(); err != nil {
		return runs.AcceptedContinuation{}, false, err
	}
	return value, true, nil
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

func (s *acceptedContinuationStore) FindSubtreeCancellation(ctx context.Context, rootRunID identity.RunID) (runs.AcceptedSubtreeCancellation, bool, error) {
	record, found, err := s.find(ctx, rootRunID, cancellationFilter)
	if err != nil || !found {
		return runs.AcceptedSubtreeCancellation{}, false, err
	}
	value := runs.AcceptedSubtreeCancellation{
		SessionID: record.SessionID, Pending: record.Pending, TargetRunID: record.CanceledRunID,
		Segments: record.Segments,
	}
	if err := value.Validate(); err != nil {
		return runs.AcceptedSubtreeCancellation{}, false, err
	}
	return value, true, nil
}

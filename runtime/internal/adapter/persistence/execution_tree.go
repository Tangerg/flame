package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (s *ExecutorCheckpointStore) LoadExecutionTree(ctx context.Context, runID identity.RunID) (runs.ExecutionTreeHead, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (runs.ExecutionTreeHead, bool, error) {
		var head runs.ExecutionTreeHead
		head.RunID = runID
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT r.session_id, e.epoch, e.position, e.commit_id
			FROM runs r JOIN execution_log e USING(run_id)
			WHERE r.run_id = ? ORDER BY e.position DESC LIMIT 1`, runID).
			Scan(&head.SessionID, &head.Epoch, &head.Position, &head.CommitID)
		if errors.Is(err, sql.ErrNoRows) {
			return runs.ExecutionTreeHead{}, false, nil
		}
		if err != nil {
			return runs.ExecutionTreeHead{}, false, fmt.Errorf("persistence: read execution head: %w", err)
		}
		return head, true, nil
	})
}

func (s *ExecutorCheckpointStore) ReadExecutionEntries(ctx context.Context, head runs.ExecutionTreeHead, after scoperun.LSN) (runs.ExecutionEntries, error) {
	if after >= head.Position {
		return nil, nil
	}
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (runs.ExecutionEntries, error) {
		var entries runs.ExecutionEntries
		var commit string
		err := s.db.eachRow(ctx, `SELECT position, epoch, kind, body, commit_id
			FROM execution_log WHERE run_id = ? AND position > ? AND position <= ?
			ORDER BY position`, []any{head.RunID, after, head.Position}, func(row scanRow) error {
			var entry scoperun.EncodedEntry
			if err := row.Scan(&entry.LSN, &entry.Epoch, &entry.Kind, (*[]byte)(&entry.Body), &commit); err != nil {
				return err
			}
			entries = append(entries, entry)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("persistence: read execution log: %w", err)
		}
		if scoperun.LSN(len(entries)) != head.Position-after || commit != head.CommitID {
			return nil, scoperun.ErrInvalidLog
		}
		return entries, nil
	})
}

func (s *ExecutorCheckpointStore) AppendExecutionTree(ctx context.Context, update runs.ExecutionTreeUpdate) (bool, error) {
	next := update.Head()
	return scopedValue(ctx, s.db.write, func(ctx context.Context) (bool, error) {
		current, found, err := s.LoadExecutionTree(ctx, next.RunID)
		if err != nil {
			return false, err
		}
		replayed, err := update.Admit(current)
		if err != nil || replayed {
			return false, err
		}
		db := s.db.connection(ctx)
		if !found {
			var admitted bool
			if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM runs WHERE run_id=? AND session_id=? AND `+activeRootRunPredicate+`)`, next.RunID, next.SessionID).Scan(&admitted); err != nil {
				return false, fmt.Errorf("persistence: find execution root: %w", err)
			}
			if !admitted {
				return false, runs.ErrExecutionTreeCommitConflict
			}
		}
		for _, entry := range update.Entries() {
			if _, err := db.ExecContext(ctx, `INSERT INTO execution_log(run_id, position, epoch, kind, body, commit_id) VALUES(?, ?, ?, ?, ?, ?)`,
				next.RunID, entry.LSN, entry.Epoch, entry.Kind, string(entry.Body), next.CommitID); err != nil {
				return false, fmt.Errorf("persistence: extend execution log: %w", err)
			}
		}
		return true, nil
	})
}

package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type ExecutorCheckpointStore struct{ db *database }

func (s *ExecutorCheckpointStore) SaveCheckpoint(ctx context.Context, checkpoint runs.ExecutorCheckpoint) error {
	if err := checkpoint.Validate(); err != nil {
		return fmt.Errorf("persistence: save executor checkpoint: %w", err)
	}
	_, admittedWrite := ctx.Value(referenceWriteKey{}).(referenceWrite)
	if admittedWrite || len(checkpoint.Plugins) != 0 {
		if err := s.db.store.Admission().CheckAdmitted(ctx); err != nil {
			return err
		}
		if err := validateReferenceWrite(ctx, checkpoint); err != nil {
			return err
		}
	}
	return s.db.write(ctx, func(ctx context.Context) error {
		result, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO executor_checkpoints(run_id, build_id, payload)
			SELECT run_id, ?, ? FROM runs WHERE run_id=? AND session_id=? AND `+activeRootRunPredicate+`
			ON CONFLICT(run_id) DO UPDATE SET payload=excluded.payload
			WHERE build_id=excluded.build_id`, checkpoint.BuildID, checkpoint.Payload, checkpoint.RunID, checkpoint.SessionID)
		if err != nil {
			return fmt.Errorf("persistence: save executor checkpoint for run %q: %w", checkpoint.RunID, err)
		}
		written, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("persistence: inspect executor checkpoint write: %w", err)
		}
		if written != 1 {
			return fmt.Errorf("persistence: checkpoint has no matching active root and build for run %q: %w", checkpoint.RunID, runs.ErrInvalidExecutorCheckpoint)
		}
		if err := s.replacePlugins(ctx, checkpoint); err != nil {
			return err
		}
		// An accepted answer or cancellation can only resume the checkpoint
		// it claimed. The new checkpoint takes over recovery at this commit.
		return s.db.retireAcceptedContinuation(ctx, checkpoint.RunID)
	})
}

func (s *ExecutorCheckpointStore) LoadCheckpoint(ctx context.Context, rootRunID identity.RunID) (runs.ExecutorCheckpoint, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (runs.ExecutorCheckpoint, error) {
		var checkpoint runs.ExecutorCheckpoint
		checkpoint.RunID = rootRunID
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT session_id, build_id, payload
			FROM executor_checkpoints JOIN runs USING(run_id) WHERE run_id=?`, rootRunID).
			Scan(&checkpoint.SessionID, &checkpoint.BuildID, &checkpoint.Payload)
		if errors.Is(err, sql.ErrNoRows) {
			return runs.ExecutorCheckpoint{}, fmt.Errorf("persistence: load executor checkpoint %q: %w", rootRunID, runs.ErrExecutorCheckpointNotFound)
		}
		if err != nil {
			return runs.ExecutorCheckpoint{}, fmt.Errorf("persistence: load executor checkpoint %q: %w", rootRunID, err)
		}
		checkpoint.Plugins, err = checkpointPlugins(ctx, s.db, rootRunID)
		if err != nil {
			return runs.ExecutorCheckpoint{}, err
		}
		if err := checkpoint.Validate(); err != nil {
			return runs.ExecutorCheckpoint{}, fmt.Errorf("persistence: load executor checkpoint %q: %w", rootRunID, err)
		}
		return checkpoint, nil
	})
}

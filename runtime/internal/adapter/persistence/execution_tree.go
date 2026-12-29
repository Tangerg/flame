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

func (s *ExecutorCheckpointStore) LoadExecutionTree(ctx context.Context, sessionID identity.SessionID, rootID string) (runs.ExecutionTreeHead, bool, error) {
	return scopedPair(ctx, s.db.read, func(ctx context.Context) (runs.ExecutionTreeHead, bool, error) {
		head := runs.ExecutionTreeHead{SessionID: sessionID, RootID: rootID}
		err := s.db.connection(ctx).QueryRowContext(ctx, `SELECT entry.epoch, entry.position, entry.commit_id
			FROM execution_trees tree JOIN execution_log entry USING(root_id)
			WHERE tree.session_id = ? AND tree.root_id = ? ORDER BY entry.position DESC LIMIT 1`, sessionID, rootID).
			Scan(&head.Epoch, &head.Position, &head.CommitID)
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
		err := s.db.eachRow(ctx, `SELECT entry.position, entry.epoch, entry.kind, entry.body, entry.commit_id
			FROM execution_trees tree JOIN execution_log entry USING(root_id)
			WHERE tree.session_id = ? AND tree.root_id = ? AND entry.position > ? AND entry.position <= ?
			ORDER BY entry.position`, []any{head.SessionID, head.RootID, after, head.Position}, func(row scanRow) error {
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

func (s *ExecutorCheckpointStore) SaveExecutionTree(ctx context.Context, update runs.ExecutionTreeUpdate) error {
	next := update.Head()
	return s.db.write(ctx, func(ctx context.Context) error {
		current, found, err := s.LoadExecutionTree(ctx, next.SessionID, next.RootID)
		if err != nil {
			return err
		}
		replayed, err := update.Admit(current)
		if err != nil || replayed {
			return err
		}
		db := s.db.connection(ctx)
		if !found {
			if _, err := db.ExecContext(ctx, `INSERT INTO execution_trees(root_id, session_id) VALUES(?, ?)`, next.RootID, next.SessionID); err != nil {
				return fmt.Errorf("persistence: open execution log: %w", err)
			}
		}
		for _, entry := range update.Entries() {
			if _, err := db.ExecContext(ctx, `INSERT INTO execution_log(root_id, position, epoch, kind, body, commit_id) VALUES(?, ?, ?, ?, ?, ?)`,
				next.RootID, entry.LSN, entry.Epoch, entry.Kind, string(entry.Body), next.CommitID); err != nil {
				return fmt.Errorf("persistence: extend execution log: %w", err)
			}
		}
		return nil
	})
}

package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/filesystem"
)

type WorkspaceMutationStore struct {
	db       *database
	receipts *idempotencyStore
}

func (s *WorkspaceMutationStore) Record(ctx context.Context, m sessions.WorkspaceMutation) (bool, error) {
	created, err := scopedValue(ctx, s.db.independent, func(tx context.Context) (bool, error) {
		if err := validateWorkspaceMutation(m); err != nil {
			return false, err
		}
		pending, err := s.ListPending(tx)
		if err != nil {
			return false, err
		}
		for _, existing := range pending {
			conflicts, err := workspaceMutationsOverlap(existing.SessionID, existing.CWD, m.SessionID, m.CWD)
			if err != nil {
				return false, err
			}
			if !conflicts {
				continue
			}
			if existing == m {
				return false, nil
			}
			return false, sessions.ErrWorkspaceMutationPending
		}
		_, claimed, err := s.receipts.Claim(tx, operation.ReplayClaim{
			Key: m.Receipt.Key, Fingerprint: m.Receipt.Fingerprint,
		}, operation.WorkflowSettlement, nil)
		if err != nil {
			return false, err
		}
		if !claimed {
			return false, operation.ErrInProgress
		}
		if err := s.SaveOperation(tx, m.Operation); err != nil {
			return false, err
		}
		result, err := s.db.connection(tx).ExecContext(tx, `INSERT INTO pending_workspace_mutations(session_id, cwd, to_run_id, restore_history, receipt_key,operation_id,principal,before_tree,target_tree)
			 SELECT sessions.id, workspace_roots.path, runs.run_id, ?, ?, ?, ?, ?, ?
			   FROM sessions JOIN workspace_roots ON workspace_roots.id=sessions.workspace_id JOIN runs ON runs.run_id = ? AND runs.session_id = sessions.id
			  WHERE sessions.id = ? AND workspace_roots.path = ?`, m.RestoreHistory, m.Receipt.Key, m.Operation.ID, m.Receipt.Owner, m.Evidence.Before, m.Evidence.Target, m.ToRunID, m.SessionID, m.CWD)
		if err != nil {
			return false, err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return false, err
		}
		if changed != 1 {
			return false, errors.New("workspace mutation has no matching Run boundary")
		}
		return true, nil
	})
	if err != nil {
		return false, fmt.Errorf("sqlite: record workspace mutation: %w", err)
	}
	return created, nil
}

func (s *WorkspaceMutationStore) Complete(ctx context.Context, m sessions.WorkspaceMutation, write func(context.Context) ([]byte, error)) error {
	if err := validateWorkspaceMutation(m); err != nil {
		return err
	}
	err := s.db.independent(ctx, func(tx context.Context) error {
		result, err := s.db.connection(tx).ExecContext(tx, `DELETE FROM pending_workspace_mutations
		  WHERE session_id = ? AND cwd = ? AND to_run_id = ? AND restore_history = ?
		    AND receipt_key = ?
		    AND EXISTS (
		        SELECT 1 FROM idempotency_records WHERE key = receipt_key AND kind = ? AND fingerprint = ?
		    )`, m.SessionID, m.CWD, m.ToRunID, m.RestoreHistory, m.Receipt.Key, idempotencyPendingResponse, m.Receipt.Fingerprint)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed != 1 {
			return errors.New("workspace mutation lost its original intent")
		}
		payload, err := write(tx)
		if err != nil {
			return err
		}
		_, err = s.receipts.Complete(tx, operation.ReplayRecord{
			Key: m.Receipt.Key, Fingerprint: m.Receipt.Fingerprint, Payload: payload,
		})
		return err
	})
	if err != nil {
		return fmt.Errorf("sqlite: complete workspace mutation: %w", err)
	}
	return nil
}

func (s *WorkspaceMutationStore) SessionPending(ctx context.Context, sessionID identity.SessionID) (bool, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (bool, error) {
		var pending bool
		err := s.db.connection(ctx).QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM pending_workspace_mutations WHERE session_id = ?)`, sessionID).Scan(&pending)
		if err != nil {
			return false, fmt.Errorf("sqlite: read pending workspace mutation: %w", err)
		}
		return pending, nil
	})
}

func (s *WorkspaceMutationStore) ListPending(ctx context.Context) ([]sessions.WorkspaceMutation, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]sessions.WorkspaceMutation, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT m.session_id, m.cwd, m.to_run_id, m.restore_history,
			   m.receipt_key, r.fingerprint,m.principal,m.before_tree,m.target_tree,o.operation_id,o.prior_history,o.state,o.updated_at
			  FROM pending_workspace_mutations m JOIN history_operations o ON o.operation_id=m.operation_id AND o.session_id=m.session_id
			  LEFT JOIN idempotency_records r ON r.key = m.receipt_key AND r.kind = ?
			  ORDER BY m.session_id`, idempotencyPendingResponse)
		if err != nil {
			return nil, fmt.Errorf("sqlite: list pending workspace mutations: %w", err)
		}
		defer rows.Close()
		var pending []sessions.WorkspaceMutation
		for rows.Next() {
			var m sessions.WorkspaceMutation
			var updated int64
			if err := rows.Scan(&m.SessionID, &m.CWD, &m.ToRunID, &m.RestoreHistory, &m.Receipt.Key, &m.Receipt.Fingerprint, &m.Receipt.Owner, &m.Evidence.Before, &m.Evidence.Target, &m.Operation.ID, &m.Operation.PriorHistoryID, &m.Operation.State, &updated); err != nil {
				return nil, fmt.Errorf("sqlite: scan pending workspace mutation: %w", err)
			}
			m.Operation.SessionID = m.SessionID
			m.Operation.Files = true
			m.Operation.UpdatedAt = time.Unix(0, updated).UTC()
			if err := validateWorkspaceMutation(m); err != nil {
				return nil, err
			}
			for _, existing := range pending {
				conflicts, err := workspaceMutationsOverlap(existing.SessionID, existing.CWD, m.SessionID, m.CWD)
				if err != nil {
					return nil, err
				}
				if conflicts {
					return nil, errors.New("sqlite: retained workspace mutations have overlapping ownership")
				}
			}
			pending = append(pending, m)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("sqlite: iterate pending workspace mutations: %w", err)
		}
		return pending, nil
	})
}

func validateWorkspaceMutation(m sessions.WorkspaceMutation) error {
	if err := validateResource("workspace mutation", m.SessionID); err != nil {
		return err
	}
	if err := validateResource("workspace mutation", m.ToRunID); err != nil {
		return err
	}
	if m.Operation.ID == "" || m.Operation.SessionID != m.SessionID || m.Evidence.Before == "" || m.Evidence.Target == "" || m.Receipt.Owner == "" {
		return errors.New("sqlite: incomplete workspace mutation evidence")
	}
	if m.CWD == "" {
		return errors.New("sqlite: workspace mutation has no working tree")
	}
	return nil
}

func workspaceMutationsOverlap(leftSessionID identity.SessionID, leftPath string, rightSessionID identity.SessionID, rightPath string) (bool, error) {
	if leftSessionID == rightSessionID {
		return true, nil
	}
	if leftPath == "" || rightPath == "" {
		return false, nil
	}
	return filesystem.PathsOverlap(leftPath, rightPath)
}

func (s *WorkspaceMutationStore) SaveOperation(ctx context.Context, m sessions.Maintenance) error {
	return s.db.write(ctx, func(tx context.Context) error {
		result, err := s.db.connection(tx).ExecContext(tx, `INSERT INTO history_operations(operation_id,session_id,prior_history,installed_history,files,state,updated_at)
 VALUES(?,?,?,?,?,?,?) ON CONFLICT(operation_id) DO UPDATE SET state=excluded.state,installed_history=excluded.installed_history,updated_at=excluded.updated_at
 WHERE history_operations.session_id=excluded.session_id AND history_operations.prior_history=excluded.prior_history AND history_operations.state IN (?,?)`, m.ID, m.SessionID, m.PriorHistoryID, m.HistoryID, m.Files, m.State, m.UpdatedAt.UnixNano(), sessions.Restoring, sessions.NeedsReconciliation)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("sqlite: history operation already settled")
		}
		return nil
	})
}

func (s *WorkspaceMutationStore) Operation(ctx context.Context, id identity.SessionID, operationID string) (sessions.Maintenance, error) {
	return scopedValue(ctx, s.db.read, func(tx context.Context) (sessions.Maintenance, error) {
		return s.db.readMaintenance(tx, id, operationID)
	})
}
func (db *database) readMaintenance(ctx context.Context, id identity.SessionID, operationID string) (sessions.Maintenance, error) {
	m := sessions.Maintenance{ID: operationID, SessionID: id}
	var updated int64
	err := db.connection(ctx).QueryRowContext(ctx, `SELECT prior_history,installed_history,files,state,updated_at FROM history_operations WHERE operation_id=? AND session_id=?`, operationID, id).Scan(&m.PriorHistoryID, &m.HistoryID, &m.Files, &m.State, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return m, sessions.ErrOperationNotFound
	}
	m.UpdatedAt = time.Unix(0, updated).UTC()
	return m, err
}

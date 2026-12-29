package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type WorkspaceMutationStore struct {
	db       *database
	receipts *idempotencyStore
}

func (s *WorkspaceMutationStore) Record(ctx context.Context, m sessions.WorkspaceMutation) error {
	err := s.db.independent(ctx, func(ctx context.Context) error {
		if err := validateWorkspaceMutation(m); err != nil {
			return err
		}
		pending, err := s.ListPending(ctx)
		if err != nil {
			return err
		}
		for _, existing := range pending {
			conflicts, err := workspaceMutationsOverlap(existing.SessionID, existing.Workspace.Path(), m.SessionID, m.Workspace.Path())
			if err != nil {
				return err
			}
			if conflicts {
				return sessions.ErrWorkspaceMutationPending
			}
		}
		_, claimed, err := s.receipts.Claim(ctx, operation.ReplayClaim{
			Key: m.Receipt.Key, Fingerprint: m.Receipt.Fingerprint,
		}, operation.WorkflowSettlement, nil)
		if err != nil {
			return err
		}
		if !claimed {
			return operation.ErrInProgress
		}
		if err := s.SaveOperation(ctx, m.Operation); err != nil {
			return err
		}
		result, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO pending_workspace_mutations(session_id, workspace_id, to_run_id, opening_item_id, restore_history, receipt_key,operation_id,principal,before_tree,target_tree)
			 SELECT sessions.id, sessions.workspace_id, runs.run_id, ?, ?, ?, ?, ?, ?, ?
			   FROM sessions JOIN runs ON runs.run_id = ? AND runs.session_id = sessions.id
			  WHERE sessions.id = ? AND sessions.workspace_id = ?`, m.Boundary.Opening, m.RestoreHistory, m.Receipt.Key, m.Operation.ID, m.Receipt.Owner, m.Evidence.Before, m.Evidence.Target, m.Boundary.Through, m.SessionID, m.Workspace.ID())
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed != 1 {
			return errors.New("workspace mutation has no matching run boundary")
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("persistence: record workspace mutation: %w", err)
	}
	return nil
}

func (s *WorkspaceMutationStore) Complete(ctx context.Context, m sessions.WorkspaceMutation, write func(context.Context) ([]byte, error)) error {
	if err := validateWorkspaceMutation(m); err != nil {
		return err
	}
	err := s.db.independent(ctx, func(ctx context.Context) error {
		result, err := s.db.connection(ctx).ExecContext(ctx, `DELETE FROM pending_workspace_mutations
		  WHERE session_id = ? AND workspace_id = ? AND to_run_id = ? AND opening_item_id = ? AND restore_history = ?
		    AND receipt_key = ?
		    AND EXISTS (
		        SELECT 1 FROM idempotency_records WHERE key = receipt_key AND kind = ? AND fingerprint = ?
		    )`, m.SessionID, m.Workspace.ID(), m.Boundary.Through, m.Boundary.Opening, m.RestoreHistory, m.Receipt.Key, idempotencyPendingResponse, m.Receipt.Fingerprint)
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
		payload, err := write(ctx)
		if err != nil {
			return err
		}
		_, err = s.receipts.Complete(ctx, operation.ReplayRecord{
			Key: m.Receipt.Key, Fingerprint: m.Receipt.Fingerprint, Payload: payload,
		})
		return err
	})
	if err != nil {
		return fmt.Errorf("persistence: complete workspace mutation: %w", err)
	}
	return nil
}

func (s *WorkspaceMutationStore) SessionPending(ctx context.Context, sessionID identity.SessionID) (bool, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (bool, error) {
		var pending bool
		err := s.db.connection(ctx).QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM pending_workspace_mutations WHERE session_id = ?)`, sessionID).Scan(&pending)
		if err != nil {
			return false, fmt.Errorf("persistence: read pending workspace mutation: %w", err)
		}
		return pending, nil
	})
}

func (s *WorkspaceMutationStore) ListPending(ctx context.Context) ([]sessions.WorkspaceMutation, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) ([]sessions.WorkspaceMutation, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, `SELECT m.session_id, m.workspace_id, w.path, m.to_run_id, m.opening_item_id, m.restore_history,
			   m.receipt_key, r.fingerprint,m.principal,m.before_tree,m.target_tree,o.operation_id,o.prior_history,o.state,o.updated_at
			  FROM pending_workspace_mutations m JOIN workspace_roots w ON w.id=m.workspace_id
			  JOIN history_operations o ON o.operation_id=m.operation_id AND o.session_id=m.session_id
			  LEFT JOIN idempotency_records r ON r.key = m.receipt_key AND r.kind = ?
			  ORDER BY m.session_id`, idempotencyPendingResponse)
		if err != nil {
			return nil, fmt.Errorf("persistence: list pending workspace mutations: %w", err)
		}
		defer rows.Close()
		var pending []sessions.WorkspaceMutation
		for rows.Next() {
			var m sessions.WorkspaceMutation
			var updated int64
			var id, path string
			if err := rows.Scan(&m.SessionID, &id, &path, &m.Boundary.Through, &m.Boundary.Opening, &m.RestoreHistory, &m.Receipt.Key, &m.Receipt.Fingerprint, &m.Receipt.Owner, &m.Evidence.Before, &m.Evidence.Target, &m.Operation.ID, &m.Operation.PriorHistoryID, &m.Operation.State, &updated); err != nil {
				return nil, fmt.Errorf("persistence: scan pending workspace mutation: %w", err)
			}
			m.Workspace, err = session.NewWorkspace(id, path)
			if err != nil {
				return nil, err
			}
			m.Operation.SessionID = m.SessionID
			m.Operation.Files = true
			m.Operation.UpdatedAt = time.Unix(0, updated).UTC()
			if err := validateWorkspaceMutation(m); err != nil {
				return nil, err
			}
			for _, existing := range pending {
				conflicts, err := workspaceMutationsOverlap(existing.SessionID, existing.Workspace.Path(), m.SessionID, m.Workspace.Path())
				if err != nil {
					return nil, err
				}
				if conflicts {
					return nil, errors.New("persistence: retained workspace mutations have overlapping ownership")
				}
			}
			pending = append(pending, m)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("persistence: iterate pending workspace mutations: %w", err)
		}
		return pending, nil
	})
}

func validateWorkspaceMutation(m sessions.WorkspaceMutation) error {
	if err := validateResource("workspace mutation", m.SessionID); err != nil {
		return err
	}
	if err := validateResource("workspace mutation", m.Boundary.Through); err != nil {
		return err
	}
	if m.Operation.ID == "" || m.Operation.SessionID != m.SessionID || m.Evidence.Before == "" || m.Evidence.Target == "" || m.Receipt.Owner == "" {
		return errors.New("persistence: incomplete workspace mutation evidence")
	}
	return m.Workspace.Validate()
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
	return s.db.write(ctx, func(ctx context.Context) error {
		result, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO history_operations(operation_id,session_id,prior_history,installed_history,files,state,updated_at)
 VALUES(?,?,?,?,?,?,?) ON CONFLICT(operation_id) DO UPDATE SET state=excluded.state,installed_history=excluded.installed_history,updated_at=excluded.updated_at
 WHERE history_operations.session_id=excluded.session_id AND history_operations.prior_history=excluded.prior_history AND history_operations.state=?`, m.ID, m.SessionID, m.PriorHistoryID, m.HistoryID, m.Files, m.State, m.UpdatedAt.UnixNano(), sessions.Restoring)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("persistence: history operation already settled")
		}
		return nil
	})
}

func (s *WorkspaceMutationStore) Operation(ctx context.Context, id identity.SessionID, operationID string) (sessions.Maintenance, error) {
	return scopedValue(ctx, s.db.read, func(ctx context.Context) (sessions.Maintenance, error) {
		return s.db.readMaintenance(ctx, id, operationID)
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

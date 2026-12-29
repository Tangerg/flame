package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

func (s *SessionStores) AdmitWorktreeFork(ctx context.Context, intent sessions.WorktreeForkIntent, plan sessions.ForkPlan) error {
	history, err := newForkHistory(plan)
	if err != nil {
		return fmt.Errorf("persistence: freeze fork history: %w", err)
	}
	return s.tx(ctx, func(ctx context.Context) error {
		if err := s.requireForkParent(ctx, plan); err != nil {
			return err
		}
		if _, claimed, err := s.replay.Claim(ctx, intent.Receipt, operation.WorkflowSettlement, nil); err != nil {
			return err
		} else if !claimed {
			return operation.ErrInProgress
		}
		tree := intent.Checkout
		if err := recordWorkspace(ctx, s.db.connection(ctx), tree.Source); err != nil {
			return err
		}
		row, err := s.db.connection(ctx).ExecContext(ctx, `INSERT INTO pending_worktree_forks(
			checkout_id, checkout_path, source_id, repository, base, patch, writer_id, receipt_key, history
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(checkout_id) DO NOTHING`,
			tree.ID, tree.Path, tree.Source.ID(), tree.Repository, tree.Head, tree.Patch, intent.WriteID, intent.Receipt.Key, stagedFork.Of(history))
		if err != nil {
			return fmt.Errorf("persistence: admit worktree fork: %w", err)
		}
		inserted, err := row.RowsAffected()
		if err != nil {
			return err
		}
		if inserted == 0 {
			return session.ErrRevisionConflict
		}
		return nil
	})
}

const pendingForksQuery = `SELECT f.checkout_id, f.checkout_path, f.source_id, root.path, f.repository, f.base, f.patch,
	f.writer_id, f.receipt_key, r.fingerprint
	FROM pending_worktree_forks f
	JOIN workspace_roots root ON root.id = f.source_id
	JOIN idempotency_records r ON r.key = f.receipt_key`

func (s *SessionStores) PendingWorktreeFork(ctx context.Context, receipt operation.ReplayClaim) (sessions.WorktreeForkIntent, error) {
	return scopedValue(ctx, s.readSnapshot, func(ctx context.Context) (sessions.WorktreeForkIntent, error) {
		row := s.db.connection(ctx).QueryRowContext(ctx, pendingForksQuery+` WHERE f.receipt_key = ? AND r.fingerprint = ?`, receipt.Key, receipt.Fingerprint)
		intent, err := scanWorktreeFork(row)
		if errors.Is(err, sql.ErrNoRows) {
			return sessions.WorktreeForkIntent{}, operation.ErrClaimLost
		}
		return intent, err
	})
}

func (s *SessionStores) PendingWorktreeForks(ctx context.Context) ([]sessions.WorktreeForkIntent, error) {
	return scopedValue(ctx, s.readSnapshot, func(ctx context.Context) ([]sessions.WorktreeForkIntent, error) {
		rows, err := s.db.connection(ctx).QueryContext(ctx, pendingForksQuery+` ORDER BY f.checkout_id`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var pending []sessions.WorktreeForkIntent
		for rows.Next() {
			intent, err := scanWorktreeFork(rows)
			if err != nil {
				return nil, err
			}
			pending = append(pending, intent)
		}
		return pending, rows.Err()
	})
}

func scanWorktreeFork(row scanRow) (sessions.WorktreeForkIntent, error) {
	var intent sessions.WorktreeForkIntent
	tree := &intent.Checkout
	var id, path string
	if err := row.Scan(&tree.ID, &tree.Path, &id, &path, &tree.Repository, &tree.Head, &tree.Patch,
		&intent.WriteID, &intent.Receipt.Key, &intent.Receipt.Fingerprint); err != nil {
		return sessions.WorktreeForkIntent{}, err
	}
	source, err := session.NewWorkspace(id, path)
	if err != nil {
		return sessions.WorktreeForkIntent{}, err
	}
	tree.Source = source
	return intent, nil
}

func (s *SessionStores) WorktreeForkPending(ctx context.Context, checkoutID string) (bool, error) {
	return scopedValue(ctx, s.readSnapshot, func(ctx context.Context) (bool, error) {
		var pending bool
		err := s.db.connection(ctx).QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM pending_worktree_forks WHERE checkout_id = ?)`, checkoutID).Scan(&pending)
		return pending, err
	})
}

func (s *SessionStores) PublishWorktreeFork(ctx context.Context, intent sessions.WorktreeForkIntent, bound session.Workspace, refusal []byte, encode sessions.ForkEncoder) (*sessions.ForkPublication, error) {
	var publication *sessions.ForkPublication
	err := s.tx(ctx, func(ctx context.Context) error {
		// The draft is consumed in the transaction that makes the child and
		// its receipt visible. The source Session can change after admission.
		var draft forkHistory
		err := s.db.connection(ctx).QueryRowContext(ctx,
			`DELETE FROM pending_worktree_forks WHERE receipt_key = ? AND writer_id = ? RETURNING history`,
			intent.Receipt.Key, intent.WriteID).Scan(stagedFork.Into(&draft))
		if err != nil {
			return err
		}
		payload := refusal
		if len(refusal) == 0 {
			history, plan, err := draft.restore(bound)
			if err != nil {
				return err
			}
			entry, err := s.insertFork(ctx, history, draft.PlanBoundaries, plan)
			if err != nil {
				return err
			}
			payload, err = encode(ctx, sessions.ForkResult{Child: entry, Original: draft.Origin})
			if err != nil {
				return err
			}
			publication = &sessions.ForkPublication{History: history, HasPlan: plan != nil}
		}
		_, err = s.replay.Complete(ctx, operation.ReplayRecord{
			Key: intent.Receipt.Key, Fingerprint: intent.Receipt.Fingerprint, Payload: payload,
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("persistence: publish worktree fork: %w", err)
	}
	return publication, nil
}

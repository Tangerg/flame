package runs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/samber/lo"
)

type RecoveryCandidate struct {
	SessionID identity.SessionID
	ActiveRoot
}

type RecoveryStore interface {
	terminationSource
	openToolInvocationReader
	ListRecoveryCandidates(context.Context) ([]RecoveryCandidate, error)
	RecoveryTree(context.Context, identity.RunID) ([]run.Run, error)
	Pending(context.Context, identity.RunID) (Pending, bool, error)
	LatestItemTime(context.Context, identity.SessionID) (time.Time, error)
	SessionByID(ctx context.Context, sessionID identity.SessionID) (session.Session, error)
	CheckpointReader
	CommitRecovery(ctx context.Context, commit RecoveryCommit) error
}

// WaitingExecutions tells which waiting executions can never go on. One whose
// plugin cannot run right now is not lost. An error leaves that undecided, so
// startup must stop without writes.
type WaitingExecutions interface {
	WaitingLoss(ctx context.Context, continuation ExecutionContinuation) (loss run.LossReason, lost bool, err error)
}

type recoveryAdmissions interface {
	AcquireRecoverySession(ctx context.Context, sessionID identity.SessionID) (release func(), ok bool, err error)
}

type Recovery struct {
	store         RecoveryStore
	cancellations *Cancellations
	waiting       WaitingExecutions
	admissions    recoveryAdmissions
	invalidations invalidation.Publish
}

func NewRecovery(
	store RecoveryStore,
	cancellations *Cancellations,
	waiting WaitingExecutions,
	admissions recoveryAdmissions,
	invalidations invalidation.Publish,
) (*Recovery, error) {
	if lo.IsNil(store) {
		return nil, errors.New("runs: recovery store is required")
	}
	if cancellations == nil {
		return nil, errors.New("runs: cancellations are required")
	}
	if lo.IsNil(waiting) {
		return nil, errors.New("runs: waiting executions are required")
	}
	if lo.IsNil(admissions) {
		return nil, errors.New("runs: recovery admissions are required")
	}
	if invalidations == nil {
		return nil, errors.New("runs: recovery invalidations are required")
	}
	return &Recovery{
		store:         store,
		cancellations: cancellations,
		waiting:       waiting,
		admissions:    admissions,
		invalidations: invalidations,
	}, nil
}

func (r *Recovery) Reconcile(ctx context.Context) error {
	if err := r.cancellations.ReviveAcceptedSubtreeCancellations(ctx); err != nil {
		return err
	}
	if err := r.reconcileTrees(ctx); err != nil {
		return err
	}
	return r.cancellations.ResumeAccepted(ctx)
}

func (r *Recovery) reconcileTrees(ctx context.Context) error {
	candidates, err := r.store.ListRecoveryCandidates(ctx)
	if err != nil {
		return fmt.Errorf("runs: load recovery candidates: %w", err)
	}
	var commit RecoveryCommit
	for _, candidate := range candidates {
		release, ok, err := r.admissions.AcquireRecoverySession(ctx, candidate.SessionID)
		if err != nil {
			return fmt.Errorf("runs: acquire recovery session %q: %w", candidate.SessionID, err)
		}
		if !ok {
			continue
		}
		defer release()
		values, err := r.store.RecoveryTree(ctx, candidate.ID)
		if err != nil {
			return err
		}
		if len(values) == 0 {
			continue
		}
		tree, err := r.readRecoveryTree(ctx, candidate.ID, values)
		if err != nil {
			return fmt.Errorf("runs: load recovery tree %q: %w", candidate.ID, err)
		}
		reason, lost, err := r.treeLoss(ctx, tree)
		if err != nil {
			return err
		}
		if !lost && len(tree.attempts) == 0 {
			continue
		}
		at := treeTime(slices.Values(values))
		for _, attempt := range tree.attempts {
			if attempt.StartedAt.After(at) {
				at = attempt.StartedAt
			}
		}
		if lost {
			latest, err := r.store.LatestItemTime(ctx, candidate.SessionID)
			if err != nil {
				return err
			}
			if latest.After(at) {
				at = latest
			}
			ending := run.Lost{Loss: run.Loss{Reason: reason}}
			change, err := tree.terminate(ctx, r.store, ending, at, tree.items, tree.attempts)
			if err != nil {
				return err
			}
			commit.trees = append(commit.trees, change)
		}
		for _, attempt := range tree.attempts {
			attempt.State, attempt.FinishedAt = ToolInvocationIncomplete, at
			commit.toolAttempts = append(commit.toolAttempts, attempt)
		}
	}
	if len(commit.trees) == 0 && len(commit.toolAttempts) == 0 {
		return nil
	}
	if err := r.store.CommitRecovery(ctx, commit); err != nil {
		return fmt.Errorf("runs: commit ownership recovery: %w", err)
	}
	for tree := range commit.LostTrees() {
		tree.publish(r.invalidations)
	}
	return nil
}

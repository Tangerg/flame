package segment

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"

	framehost "github.com/Tangerg/frame/runtime/host"
)

func (e *Effects) CommitWaitingSubtreeCancellation(
	ctx context.Context,
	commit runs.WaitingSubtreeCancellationCommit,
) error {
	var projected bool
	checkpoint := commit.Checkpoint()
	err := e.runCheckpointTx(ctx, commit.CommitID().String(), &checkpoint, func(ctx context.Context) error {
		if err := e.claimWaitingCancellation(ctx, commit); err != nil {
			return err
		}
		if err := e.persistWaitingCancellationProjection(ctx, commit); err != nil {
			return err
		}
		if err := e.terminalizeWaitingCancellationRuns(ctx, commit.TerminalRuns()); err != nil {
			return err
		}
		if err := e.persistWaitingCancellationDisposition(ctx, commit); err != nil {
			return err
		}
		if err := e.acceptedContinuations.PutSubtreeCancellation(ctx, commit.AcceptedCancellation()); err != nil {
			return err
		}
		projected = true
		return nil
	})
	if errors.Is(err, framehost.ErrRecoveryRequired) {
		return err
	}
	if err != nil {
		if projected {
			settled, settleErr := e.reconcileWaitingCancellation(ctx, commit)
			if settled {
				return nil
			}
			err = errors.Join(err, settleErr)
		}
		return fmt.Errorf(
			"segment: commit waiting child Run %q cancellation in root Run %q: %w",
			commit.TargetRunID(),
			commit.RootRunID(),
			err,
		)
	}
	return nil
}

func (e *Effects) claimWaitingCancellation(
	ctx context.Context,
	commit runs.WaitingSubtreeCancellationCommit,
) error {
	pending, found, err := e.interrupts.Consume(ctx, commit.RootRunID())
	if err != nil {
		return fmt.Errorf(
			"segment: claim waiting cancellation interrupt for root Run %q: %w",
			commit.RootRunID(),
			err,
		)
	}
	if !found {
		return fmt.Errorf(
			"%w: waiting cancellation interrupt for root Run %q is no longer open",
			run.ErrSessionBusy,
			commit.RootRunID(),
		)
	}
	if !pending.Equal(commit.ExpectedPending()) {
		return fmt.Errorf(
			"%w: waiting cancellation interrupt for root Run %q changed after preparation",
			run.ErrSessionBusy,
			commit.RootRunID(),
		)
	}
	return nil
}

func (e *Effects) persistWaitingCancellationProjection(
	ctx context.Context,
	commit runs.WaitingSubtreeCancellationCommit,
) error {
	if err := e.executorCheckpoints.SaveCheckpoint(ctx, commit.Checkpoint()); err != nil {
		return fmt.Errorf(
			"segment: persist checkpoint for waiting child Run %q in root Run %q: %w",
			commit.TargetRunID(),
			commit.RootRunID(),
			err,
		)
	}
	for _, item := range commit.TerminalItems() {
		if err := e.itemReplacer.ReplaceItem(ctx, item); err != nil {
			return fmt.Errorf(
				"segment: settle interrupted Item %q for canceled Run %q: %w",
				item.Expected().ID(),
				item.Expected().RunID(),
				err,
			)
		}
	}
	return nil
}

func (e *Effects) terminalizeWaitingCancellationRuns(ctx context.Context, planned []run.Replacement) error {
	for _, replacement := range planned {
		if err := e.runState.Terminalize(ctx, replacement); err != nil {
			return fmt.Errorf("segment: terminalize canceled Run %q: %w", replacement.State().ID(), err)
		}
	}
	return nil
}

func (e *Effects) persistWaitingCancellationDisposition(
	ctx context.Context,
	commit runs.WaitingSubtreeCancellationCommit,
) error {
	if remaining, stillWaiting := commit.RemainingPending(); stillWaiting {
		if err := e.interrupts.Open(ctx, remaining); err != nil {
			return fmt.Errorf(
				"segment: persist reduced interrupt for root Run %q: %w",
				commit.RootRunID(),
				err,
			)
		}
		if err := e.runState.RecordWaitingRunCommit(
			ctx, commit.SessionID(), commit.RootRunID(), commit.CommitID(),
		); err != nil {
			return fmt.Errorf("segment: record waiting cancellation commit receipt: %w", err)
		}
		return nil
	}
	for _, replacement := range commit.ResumedRuns() {
		resumed := replacement.State()
		if err := e.runState.Resume(ctx, replacement); err != nil {
			return fmt.Errorf("segment: resume surviving Run %q: %w", resumed.ID(), err)
		}
	}
	for _, event := range commit.OpeningEvents() {
		if err := e.applyCommit(ctx, event); err != nil {
			return fmt.Errorf(
				"segment: persist opening projection for surviving Run %q: %w",
				event.RunID,
				err,
			)
		}
	}
	if err := e.runState.RecordRunCommit(
		ctx, commit.SessionID(), commit.RootRunID(), commit.ResultRoot().ActiveSegmentID(), commit.CommitID(),
	); err != nil {
		return fmt.Errorf("segment: record resumed waiting cancellation commit receipt: %w", err)
	}
	return nil
}

func (e *Effects) reconcileWaitingCancellation(ctx context.Context, commit runs.WaitingSubtreeCancellationCommit) (bool, error) {
	reconcileCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		runCommitReconciliationTimeout,
	)
	defer cancel()
	settled, err := e.runState.RunCommitCommitted(
		reconcileCtx, commit.SessionID(), commit.RootRunID(), commit.ResultRoot().ActiveSegmentID(), commit.CommitID(),
	)
	if err != nil {
		return false, fmt.Errorf(
			"segment: reconcile waiting cancellation commit: %w",
			err,
		)
	}
	return settled, nil
}

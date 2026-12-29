package runs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

func parkedTreeLoss(
	ctx context.Context,
	tree recoveryRunTree,
	pending Pending,
	sess session.Session,
	items []transcript.Item,
	store RecoveryStore,
	waiting WaitingExecutions,
) (loss run.LossReason, lost bool, err error) {
	values := make([]run.Run, 0, len(tree.postorder))
	for _, runID := range tree.postorder {
		values = append(values, tree.runsByID[runID])
	}
	if err := pending.ValidateProjection(values, items); err != nil {
		return "", false, fmt.Errorf("runs: validate recovery run tree %q: %w", tree.root.ID(), err)
	}

	rootContinuation := pending.Root()
	// Isolated workspaces are never snapshotted, so a restart destroys the world the
	// tree was parked in.
	if sess.Isolated() {
		return run.LossIsolatedWorkspace, true, nil
	}
	checkpoint, err := store.LoadExecutorCheckpoint(ctx, rootContinuation.MemberID)
	if errors.Is(err, ErrExecutorCheckpointNotFound) || errors.Is(err, ErrInvalidExecutorCheckpoint) {
		return lostWaitingState(ctx, tree, rootContinuation.MemberID, err), true, nil
	}
	if err != nil {
		return "", false, fmt.Errorf(
			"runs: load executor checkpoint %q for recovery: %w",
			rootContinuation.MemberID,
			err,
		)
	}
	if err := checkpoint.ValidateOwnership(rootContinuation.MemberID, tree.root.SessionID()); err != nil {
		return lostWaitingState(ctx, tree, rootContinuation.MemberID, err), true, nil
	}
	continuation, err := executionContinuationFromPending(pending, checkpoint, values, sess)
	if err != nil {
		return "", false, fmt.Errorf(
			"runs: build execution continuation %q for recovery: %w",
			rootContinuation.MemberID,
			err,
		)
	}
	loss, lost, err = waiting.WaitingLoss(ctx, continuation)
	if err != nil {
		return "", false, fmt.Errorf("runs: probe waiting execution %q: %w", rootContinuation.MemberID, err)
	}
	return loss, lost, nil
}

// The cause can name paths or payload details, so it goes to the operator log
// rather than the Loss.
func lostWaitingState(ctx context.Context, tree recoveryRunTree, memberID string, cause error) run.LossReason {
	slog.WarnContext(ctx, "runs: waiting run tree is not resumable",
		telemetry.SessionID(tree.root.SessionID()),
		telemetry.RunID(tree.root.ID()),
		slog.Any("executor.member.id", memberID),
		telemetry.RunLoss(string(run.LossWaitingStateUnavailable)),
		telemetry.Error(cause),
	)
	return run.LossWaitingStateUnavailable
}

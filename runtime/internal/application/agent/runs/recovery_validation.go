package runs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func parkedTreeLoss(
	ctx context.Context,
	tree activeTree,
	pending Pending,
	sess session.Session,
	store RecoveryStore,
	waiting WaitingExecutions,
) (loss run.LossReason, lost bool, err error) {
	rootContinuation := pending.Root()
	// Isolated workspaces are never snapshotted, so a restart destroys the world the
	// tree was parked in.
	if sess.Isolated() {
		return run.LossIsolatedWorkspace, true, nil
	}
	checkpoint, err := store.LoadCheckpoint(ctx, rootContinuation.RunID)
	if errors.Is(err, ErrExecutorCheckpointNotFound) || errors.Is(err, ErrInvalidExecutorCheckpoint) {
		return lostWaitingState(ctx, tree, rootContinuation.MemberID, err), true, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("runs: load executor checkpoint %q for recovery: %w", rootContinuation.MemberID, err)
	}
	if err := checkpoint.ValidateOwnership(rootContinuation.MemberID, tree.root.SessionID()); err != nil {
		return lostWaitingState(ctx, tree, rootContinuation.MemberID, err), true, nil
	}
	continuation, err := executionContinuationFromPending(pending, checkpoint, tree.orderedRuns(), sess)
	if err != nil {
		return "", false, fmt.Errorf("runs: build execution continuation %q for recovery: %w", rootContinuation.MemberID, err)
	}
	loss, lost, err = waiting.WaitingLoss(ctx, continuation)
	if err != nil {
		return "", false, fmt.Errorf("runs: probe waiting execution %q: %w", rootContinuation.MemberID, err)
	}
	return loss, lost, nil
}

// The cause can name paths or payload details, so it goes to the operator log
// rather than the Loss.
func lostWaitingState(ctx context.Context, tree activeTree, memberID scoperun.ProcessID, cause error) run.LossReason {
	slog.WarnContext(ctx, "runs: waiting run tree is not resumable",
		telemetry.SessionID(tree.root.SessionID()),
		telemetry.RunID(tree.root.ID()),
		slog.String("executor.member.id", memberID.String()),
		telemetry.RunLoss(string(run.LossWaitingStateUnavailable)),
		telemetry.Error(cause),
	)
	return run.LossWaitingStateUnavailable
}

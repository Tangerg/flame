package execution

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

// admitRecovery decides whether recovery restores an execution now. A backend
// that could not start is left to its next use: each attempt wakes recovery, which
// would try forever.
func (i *InteractionExecutor) admitRecovery(ctx context.Context, releases []plugin.Dependency, selection flamemodel.Selection) error {
	if err := i.config.Framework.Admission().Admit(ctx, func(ctx context.Context) error {
		return plugins.RequireReleasesUnder(ctx, i.config.Framework, releases)
	}); err != nil {
		return restorationError(err)
	}
	if err := i.config.CallComposition.Pending(releases); err != nil {
		return restorationError(err)
	}
	return restorationError(i.config.ChatResolver.Pending(ctx, selection))
}

func lostWaiting(
	ctx context.Context,
	continuation runs.ExecutionContinuation,
	loss run.LossReason,
	reason string,
	cause error,
) (run.LossReason, bool, error) {
	slog.WarnContext(ctx, "execution: waiting execution is not resumable",
		telemetry.SessionID(continuation.Session.ID()),
		slog.Any("executor.id", continuation.ExecutorID),
		telemetry.RunLoss(string(loss)),
		slog.Any("reason", reason),
		telemetry.Error(cause),
	)
	return loss, true, nil
}

func (i *InteractionExecutor) WaitingLoss(ctx context.Context, continuation runs.ExecutionContinuation) (loss run.LossReason, lost bool, err error) {
	finishAssembly, err := i.sessions.beginAssembly()
	if err != nil {
		return "", false, err
	}
	defer finishAssembly()
	continuation = continuation.Clone()
	if err := continuation.Validate(); err != nil {
		return lostWaiting(ctx, continuation, run.LossWaitingStateUnavailable, "continuation is malformed", err)
	}
	if !i.acceptsBuild(continuation.Checkpoint.BuildID) {
		return lostWaiting(ctx, continuation, run.LossOtherBuild, "checkpoint belongs to another build", nil)
	}
	if continuation.Session.Isolated() {
		return lostWaiting(ctx, continuation, run.LossIsolatedWorkspace, "isolated workspace does not survive executor loss", nil)
	}
	if err := validateRestoreWorkspace(continuation); err != nil {
		if errors.Is(err, runs.ErrExecutorStateLost) {
			return lostWaiting(ctx, continuation, run.LossWorkspaceUnavailable, "restore workspace is unavailable", err)
		}
		return "", false, err
	}
	checkpoint, err := i.loadCheckpointTree(ctx, continuation)
	if err == nil {
		err = requireWaitingBoundary(checkpoint)
	}
	if errors.Is(err, runs.ErrExecutorStateLost) {
		return lostWaiting(ctx, continuation, run.LossWaitingStateUnavailable, "waiting checkpoint cannot be restored", err)
	}
	if err != nil {
		return "", false, err
	}
	err = i.probeWaiting(ctx, continuation, checkpoint)
	switch {
	case errors.Is(err, runs.ErrOriginalSourcePending):
		return "", false, nil
	case errors.Is(err, runs.ErrExecutorStateLost):
		return lostWaiting(ctx, continuation, run.LossConfigurationChanged, "waiting tree cannot be assembled", err)
	default:
		return "", false, err
	}
}

func (i *InteractionExecutor) probeWaiting(ctx context.Context, continuation runs.ExecutionContinuation, checkpoint interactionCheckpointState) (err error) {
	if err := i.admitRecovery(ctx, checkpoint.plugins, continuation.Root().ModelSelection); err != nil {
		return err
	}
	ref := runs.ExecutorRef{SessionID: continuation.Session.ID(), ExecutorID: continuation.ExecutorID}
	probe, err := i.restoreInteraction(ctx, ref, continuation, &checkpoint)
	if err != nil {
		return fmt.Errorf("execution: assemble interaction checkpoint probe: %w", err)
	}
	defer func() { err = errors.Join(err, i.discardInteraction(probe)) }()
	return probe.bindContinuationTree(ctx, continuation, checkpoint, false)
}

var _ runs.WaitingExecutions = (*InteractionExecutor)(nil)

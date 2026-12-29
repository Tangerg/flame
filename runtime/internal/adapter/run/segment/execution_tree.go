package segment

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	framehost "github.com/Tangerg/frame/runtime/host"
)

func (e *Effects) CommitExecutionTree(ctx context.Context, tree runs.ExecutionTreeCommit) error {
	var applyErr error
	err := e.runCheckpointTx(ctx, tree.Update.Head().CommitID, tree.Context, func(ctx context.Context) (err error) {
		defer func() { applyErr = err }()
		return e.applyExecutionTree(ctx, tree)
	})
	if err == nil {
		return nil
	}
	if errors.Is(err, framehost.ErrRecoveryRequired) {
		return err
	}
	if applyErr != nil {
		return err
	}
	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), runCommitReconciliationTimeout)
	defer cancel()
	return tree.Update.Reconcile(readCtx, e.executionTrees, err)
}

func (e *Effects) applyExecutionTree(ctx context.Context, tree runs.ExecutionTreeCommit) error {
	if appended, err := e.executionTrees.AppendExecutionTree(ctx, tree.Update); err != nil || !appended {
		return err
	}
	for _, steer := range tree.Steers {
		if err := e.commandAcceptances.SaveSteer(ctx, steer); err != nil {
			return err
		}
	}
	if tree.Context != nil {
		if err := e.executorCheckpoints.SaveCheckpoint(ctx, *tree.Context); err != nil {
			return err
		}
	}
	for _, started := range tree.StartedChildren {
		if err := e.applyStartedChildRun(ctx, started); err != nil {
			return err
		}
	}
	for _, aborted := range tree.AbortedChildren {
		if _, err := e.childRunStarts.Conclude(ctx, aborted, runs.ChildRunStartAborted); err != nil {
			return err
		}
	}
	for _, commit := range tree.Events {
		if err := e.applyCommit(ctx, commit); err != nil {
			return err
		}
	}
	return nil
}

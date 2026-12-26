package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *InteractionExecutor) PrepareContinuation(ctx context.Context, continuation runs.ExecutionContinuation, answers []runs.InterruptAnswer) error {
	planned, err := i.checkContinuation(ctx, continuation, answers)
	if err != nil {
		return err
	}
	for _, answer := range planned {
		if !answer.wait.Valid() {
			return fmt.Errorf("%w: new answer has no current wait", runs.ErrExecutorStateLost)
		}
	}
	return nil
}

func (i *InteractionExecutor) ValidateAcceptedContinuation(ctx context.Context, continuation runs.ExecutionContinuation, answers []runs.InterruptAnswer) error {
	if _, err := i.checkContinuation(ctx, continuation, answers); err != nil {
		return err
	}
	ref := runs.ExecutorRef{SessionID: continuation.Session.ID(), ExecutorID: continuation.ExecutorID}
	if _, err := i.session(ref); !errors.Is(err, runs.ErrExecutorNotLive) {
		return err
	}
	return i.admitRecovery(ctx, continuation.Checkpoint.Plugins, continuation.RootModelSelection())
}

func (i *InteractionExecutor) checkContinuation(ctx context.Context, continuation runs.ExecutionContinuation, answers []runs.InterruptAnswer) ([]continuationAnswer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := continuation.Validate(); err != nil {
		return nil, err
	}
	if !i.acceptsBuild(continuation.Checkpoint.BuildID) {
		return nil, fmt.Errorf("%w: continuation belongs to another build", runs.ErrExecutorStateLost)
	}
	ref := runs.ExecutorRef{SessionID: continuation.Session.ID(), ExecutorID: continuation.ExecutorID}
	if _, err := i.session(ref); errors.Is(err, runs.ErrExecutorNotLive) {
		if err := validateRestoreWorkspace(continuation); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	checkpoint, err := i.loadCheckpointTree(ctx, continuation)
	if err != nil {
		return nil, err
	}
	retired, err := continuationRetiredProcesses(checkpoint.handoff, continuation.Members)
	if err != nil {
		return nil, err
	}
	return planContinuationRelease(checkpoint.handoff, checkpoint.tree.inspection, retired, answers)
}

func continuationRetiredProcesses(cut interactionHandoff, members []runs.ExecutionMember) (retiredSubtrees, error) {
	survivors, err := continuationSurvivors(cut, members)
	if err != nil {
		return nil, err
	}
	retired := make(retiredSubtrees)
	for id, progress := range cut.progress {
		if _, survives := survivors[id]; !survives && progress.Member && id != cut.rootID {
			retired[id] = struct{}{}
		}
	}
	return retired, nil
}

func continuationSurvivors(cut interactionHandoff, members []runs.ExecutionMember) (map[scoperun.ProcessID]runs.ExecutionMember, error) {
	survivors := make(map[scoperun.ProcessID]runs.ExecutionMember)
	for _, member := range members {
		id, err := scoperun.ParseProcessID(member.MemberID)
		if err != nil {
			return nil, err
		}
		captured := cut.progress[id]
		if captured.Status != scoperun.StatusPaused || !captured.Member {
			return nil, fmt.Errorf("%w: continuation member has no captured paused owner", runs.ErrExecutorStateLost)
		}
		survivors[id] = member
	}
	for id, member := range survivors {
		parent, child := id.Parent()
		if id == cut.rootID {
			if child || !member.ParentRunID.IsZero() {
				return nil, fmt.Errorf("%w: root lineage changed", runs.ErrExecutorStateLost)
			}
			continue
		}
		owner, found := cut.progress.member(parent)
		if !found || survivors[owner].RunID != member.ParentRunID {
			return nil, fmt.Errorf("%w: child lineage changed", runs.ErrExecutorStateLost)
		}
	}
	return survivors, nil
}

package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *InteractionExecutor) PrepareContinuation(ctx context.Context, continuation runs.ExecutionContinuation, answers []runs.InterruptAnswer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := continuation.Validate(); err != nil {
		return err
	}
	if !i.acceptsBuild(continuation.Checkpoint.BuildID) {
		return fmt.Errorf("%w: continuation belongs to another build", runs.ErrExecutorStateLost)
	}
	ref := runs.ExecutorRef{SessionID: continuation.Session.ID(), ExecutorID: continuation.ExecutorID}
	if _, err := i.session(ref); errors.Is(err, runs.ErrExecutorNotLive) {
		if err := validateRestoreWorkspace(continuation); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	checkpoint, err := i.loadCheckpointTree(ctx, continuation)
	if err != nil {
		return err
	}
	tree := checkpoint.tree
	retired, err := continuationRetiredProcesses(checkpoint.handoff, tree, continuation.Members)
	if err != nil {
		return err
	}
	inspection, err := tree.Inspect()
	if err != nil {
		return err
	}
	_, err = planContinuationRelease(checkpoint.handoff, inspection, retired, answers)
	return err
}

func continuationRetiredProcesses(cut interactionHandoff, head scoperun.Log, members []runs.ExecutionMember) (map[scoperun.ProcessID]bool, error) {
	survivors, err := continuationSurvivors(cut, members)
	if err != nil {
		return nil, err
	}
	retiredRoots := make(map[scoperun.ProcessID]bool)
	for id, progress := range cut.progress {
		if progress.OwnerID == id.String() && id != cut.rootID {
			_, survives := survivors[id]
			retiredRoots[id] = !survives
		}
	}
	return retiredHandoffProcesses(cut, head, retiredRoots), nil
}

func continuationSurvivors(cut interactionHandoff, members []runs.ExecutionMember) (map[scoperun.ProcessID]runs.ExecutionMember, error) {
	survivors := make(map[scoperun.ProcessID]runs.ExecutionMember)
	for _, member := range members {
		id, err := scoperun.ParseProcessID(member.MemberID)
		if err != nil {
			return nil, err
		}
		captured := cut.progress[id]
		if captured.Status != scoperun.StatusPaused || captured.OwnerID != member.MemberID {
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
		for child && cut.progress[parent].OwnerID != parent.String() {
			parent, child = parent.Parent()
		}
		if !child || survivors[parent].RunID != member.ParentRunID {
			return nil, fmt.Errorf("%w: child lineage changed", runs.ErrExecutorStateLost)
		}
	}
	return survivors, nil
}

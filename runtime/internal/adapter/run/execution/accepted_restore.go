package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *InteractionExecutor) StageColdContinuation(ctx context.Context, continuation runs.ExecutionContinuation) (*runs.ExecutorRef, error) {
	session, restored, err := i.continuationSession(ctx, continuation.Clone())
	if err != nil || !restored {
		return nil, err
	}
	return new(session.ref), nil
}

func (i *InteractionExecutor) StageAcceptedContinuation(ctx context.Context, continuation runs.ExecutionContinuation) (runs.ExecutorRef, error) {
	continuation = continuation.Clone()
	session, restored, err := i.continuationSession(ctx, continuation)
	if err != nil {
		return runs.ExecutorRef{}, err
	}
	if !restored {
		if err := session.stageAcceptedContinuation(); err != nil {
			return runs.ExecutorRef{}, err
		}
	}
	return session.ref, nil
}

func (i *InteractionExecutor) continuationSession(ctx context.Context, continuation runs.ExecutionContinuation) (*interactionSession, bool, error) {
	if err := continuation.Validate(); err != nil {
		return nil, false, err
	}
	if !i.acceptsBuild(continuation.Checkpoint.BuildID) {
		return nil, false, fmt.Errorf("%w: continuation belongs to another build", runs.ErrExecutorStateLost)
	}
	ref := runs.ExecutorRef{SessionID: continuation.Session.ID(), ExecutorID: continuation.ExecutorID}
	session, err := i.session(ref)
	if err == nil {
		if err := session.verifyWaitingCheckpoint(continuation.Checkpoint); err != nil {
			return nil, false, err
		}
		return session, false, nil
	}
	if !errors.Is(err, runs.ErrExecutorNotLive) {
		return nil, false, err
	}
	session, err = i.restoreContinuationTree(ctx, ref, continuation, interactionBoundaryAccepted, nil)
	if err != nil {
		return nil, false, err
	}
	return session, true, nil
}

// A crash can follow the release of the tree. The handoff still owns activation
// until a survivor prepares a new Effect, which may already have reached its
// external owner by the time of recovery.
func acceptedReleaseBoundary(cut interactionHandoff, tree scoperun.TreeInspection, retired retiredSubtrees) error {
	if cut.rootID != tree.Root {
		return fmt.Errorf("%w: accepted tree root changed", runs.ErrExecutorStateLost)
	}
	unmatched := 0
	for id := range cut.progress {
		if !retired.contains(id) {
			unmatched++
		}
	}
	held := treeHeld(tree)
	for _, snapshot := range tree.Processes {
		if retired.contains(snapshot.ID) {
			continue
		}
		unmatched--
		prior, found := cut.progress[snapshot.ID]
		if !found || snapshot.Usage.PreparedEffects != prior.PreparedEffects || len(unresolvedEffects(snapshot)) > 0 {
			return fmt.Errorf("%w: accepted tree advanced beyond its handoff", runs.ErrExecutorStateLost)
		}
		if prior.Status.Terminal() {
			if snapshot.Status != prior.Status {
				return fmt.Errorf("%w: terminal accepted member changed", runs.ErrExecutorStateLost)
			}
			continue
		}
		if prior.Status != scoperun.StatusPaused {
			return fmt.Errorf("%w: accepted member was not paused at its handoff", runs.ErrExecutorStateLost)
		}
		paused := snapshot.Status == scoperun.StatusPaused
		released := snapshot.Status == scoperun.StatusRunning || snapshot.Status == scoperun.StatusWaiting
		if held && !paused || !held && !released {
			return fmt.Errorf("%w: accepted member is outside its release boundary", runs.ErrExecutorStateLost)
		}
	}
	if unmatched != 0 {
		return fmt.Errorf("%w: accepted tree membership changed", runs.ErrExecutorStateLost)
	}
	return nil
}

type retiredSubtrees map[scoperun.ProcessID]struct{}

func (r retiredSubtrees) contains(id scoperun.ProcessID) bool {
	for id.Valid() {
		if _, retired := r[id]; retired {
			return true
		}
		id, _ = id.Parent()
	}
	return false
}

// A handoff can predate a committed subtree cancellation. The surviving
// members define which part of that handoff still participates in release.
func (h interactionHandoff) retired[M any](survivors map[scoperun.ProcessID]M) retiredSubtrees {
	retired := make(retiredSubtrees)
	for id, progress := range h.progress {
		if _, survives := survivors[id]; !survives && progress.Member && id != h.rootID {
			retired[id] = struct{}{}
		}
	}
	return retired
}

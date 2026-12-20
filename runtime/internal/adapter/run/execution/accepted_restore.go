package execution

import (
	"context"
	"errors"
	"fmt"
	"maps"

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

// Scope can acknowledge some Resume controls before a crash. The handoff
// still owns activation until a survivor prepares a new Effect, which may
// already have reached its external owner by the time of recovery.
func acceptedReleaseBoundary(cut interactionHandoff, tree scoperun.TreeInspection, retired retiredSubtrees) ([]scoperun.ProcessID, bool, error) {
	if cut.rootID != tree.Root {
		return nil, false, fmt.Errorf("%w: accepted tree root changed", runs.ErrExecutorStateLost)
	}
	unmatched := 0
	for id := range cut.progress {
		if !retired.contains(id) {
			unmatched++
		}
	}
	var paused []scoperun.ProcessID
	var releaseStarted bool
	for _, snapshot := range tree.Processes {
		if retired.contains(snapshot.ID) {
			continue
		}
		unmatched--
		prior, found := cut.progress[snapshot.ID]
		if !found || snapshot.Usage.PreparedEffects != prior.PreparedEffects || hasUnknownEffects(snapshot) {
			return nil, false, fmt.Errorf("%w: accepted tree advanced beyond its handoff", runs.ErrExecutorStateLost)
		}
		if prior.Status.Terminal() {
			if snapshot.Status != prior.Status {
				return nil, false, fmt.Errorf("%w: terminal accepted member changed", runs.ErrExecutorStateLost)
			}
			continue
		}
		if prior.Status != scoperun.StatusPaused {
			return nil, false, fmt.Errorf("%w: accepted member was not paused at its handoff", runs.ErrExecutorStateLost)
		}
		switch snapshot.Status {
		case scoperun.StatusPaused:
			paused = append(paused, snapshot.ID)
		case scoperun.StatusRunning, scoperun.StatusWaiting:
			releaseStarted = true
		default:
			return nil, false, fmt.Errorf("%w: accepted member is outside its release boundary", runs.ErrExecutorStateLost)
		}
	}
	if unmatched != 0 {
		return nil, false, fmt.Errorf("%w: accepted tree membership changed", runs.ErrExecutorStateLost)
	}
	return paused, releaseStarted, nil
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

func projectedSubtrees(children map[scoperun.ProcessID]*managedDelegateCall) retiredSubtrees {
	roots := make(retiredSubtrees)
	for id, child := range children {
		if child.projected() {
			roots[id] = struct{}{}
		}
	}
	return roots
}

func (i *interactionSession) retiredSubtrees() retiredSubtrees {
	i.state.mu.Lock()
	children := maps.Clone(i.state.delegateChildren)
	i.state.mu.Unlock()
	return projectedSubtrees(children)
}

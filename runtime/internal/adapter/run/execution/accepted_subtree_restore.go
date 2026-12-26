package execution

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
)

type subtreeCancellationRestore struct {
	control     scoperun.Cancellation
	disposition runs.WaitingSubtreeDisposition
}

func (s subtreeCancellationRestore) bindMembers(continuation runs.ExecutionContinuation, checkpoint interactionCheckpointState) (runs.ExecutionContinuation, error) {
	inspection := checkpoint.tree.inspection
	retired := retiredSubtrees{s.control.Target: {}}
	if err := acceptedReleaseBoundary(checkpoint.handoff, inspection, retired); err != nil {
		// Only a settled cancellation releases the tree, so a survivor that went on
		// leaves nothing of it to restore.
		if s.disposition == runs.WaitingSubtreeResumesRunning && checkpoint.handoff.rootID == inspection.Root && !treeHeld(inspection) {
			return runs.ExecutionContinuation{}, runs.ErrSubtreeCancellationReleased
		}
		return runs.ExecutionContinuation{}, err
	}
	continuation.Members = slices.DeleteFunc(slices.Clone(continuation.Members), func(member runs.ExecutionMember) bool {
		id, err := scoperun.ParseProcessID(member.MemberID)
		if err != nil || !retired.contains(id) {
			return false
		}
		process, held := inspection.Process(id)
		return !held || process.Status.Terminal()
	})
	return runs.NewExecutionContinuation(continuation)
}

func (s subtreeCancellationRestore) retireProjection(session *interactionSession) {
	session.state.mu.Lock()
	defer session.state.mu.Unlock()
	for process, managed := range session.state.delegateChildren {
		if s.control.Target.Contains(process) {
			managed.mu.Lock()
			managed.segmentProjected = true
			managed.mu.Unlock()
		}
	}
}

type stagedSubtreeCancellation struct {
	session     *interactionSession
	control     scoperun.Cancellation
	disposition runs.WaitingSubtreeDisposition
}

func (i *InteractionExecutor) StageAcceptedSubtreeCancellation(
	ctx context.Context,
	request runs.WaitingSubtreeCancellationRequest,
	disposition runs.WaitingSubtreeDisposition,
) (runs.RecoveredSubtreeCancellation, error) {
	if !disposition.Valid() {
		return nil, fmt.Errorf("execution: invalid staged subtree cancellation disposition %q", disposition)
	}
	continuation := request.Continuation()
	if err := continuation.Validate(); err != nil {
		return nil, err
	}
	if !i.acceptsBuild(continuation.Checkpoint.BuildID) {
		return nil, fmt.Errorf("%w: accepted subtree cancellation belongs to another build", runs.ErrExecutorStateLost)
	}
	if err := i.admitRecovery(ctx, continuation.Checkpoint.Plugins, continuation.RootModelSelection()); err != nil {
		return nil, err
	}
	control, err := waitingStop(request)
	if err != nil {
		return nil, err
	}
	ref := runs.ExecutorRef{SessionID: continuation.Session.ID(), ExecutorID: continuation.ExecutorID}
	boundary := interactionBoundaryWaiting
	if disposition == runs.WaitingSubtreeResumesRunning {
		boundary = interactionBoundaryAccepted
	}
	restore := subtreeCancellationRestore{control: control, disposition: disposition}
	session, err := i.restoreContinuationTree(ctx, ref, continuation, boundary, &restore)
	if err != nil {
		return nil, err
	}
	return stagedSubtreeCancellation{session: session, control: control, disposition: disposition}, nil
}

func (s stagedSubtreeCancellation) Settle(ctx context.Context) error {
	if s.disposition == runs.WaitingSubtreeResumesRunning {
		if err := s.session.state.begin(interactionBoundaryAccepted); err != nil {
			return err
		}
		s.session.segmentClock.start()
	}
	if err := s.session.recoverInputHandoff(ctx); err != nil {
		return err
	}
	if err := s.session.settleWaitingSubtree(ctx, s.control); err != nil {
		return err
	}
	if s.disposition == runs.WaitingSubtreeStaysWaiting {
		s.session.startWorkers()
		return nil
	}
	s.session.releaseContinuation()
	s.session.startWorkers()
	return s.session.resumeTree(ctx)
}

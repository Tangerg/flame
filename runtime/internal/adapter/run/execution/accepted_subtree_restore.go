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

type stagedSubtreeCancellation struct {
	session *interactionSession
	subtreeCancellationRestore
}

func (i *InteractionExecutor) StageAcceptedSubtreeCancellation(
	ctx context.Context,
	request runs.WaitingSubtreeCancellationRequest,
	disposition runs.WaitingSubtreeDisposition,
) (runs.RecoveredSubtreeCancellation, error) {
	continuation := request.Continuation()
	if !i.acceptsBuild(continuation.Checkpoint.BuildID) {
		return nil, fmt.Errorf("%w: accepted subtree cancellation belongs to another build", runs.ErrExecutorStateLost)
	}
	if err := i.admitRecovery(ctx, continuation.Checkpoint.Plugins, continuation.Root().ModelSelection); err != nil {
		return nil, err
	}
	control, err := waitingStop(request)
	if err != nil {
		return nil, err
	}
	ref := request.ExecutorRef()
	boundary := interactionBoundaryWaiting
	if disposition == runs.WaitingSubtreeResumesRunning {
		boundary = interactionBoundaryAccepted
	}
	restore := subtreeCancellationRestore{control: control, disposition: disposition}
	session, err := i.restoreContinuationTree(ctx, ref, continuation, boundary, &restore)
	if err != nil {
		return nil, err
	}
	return stagedSubtreeCancellation{session: session, subtreeCancellationRestore: restore}, nil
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

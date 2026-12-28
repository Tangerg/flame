package runs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (c *Cancellations) cancelWaitingChild(ctx context.Context, target CancellationTarget, reason string) error {
	committed, err := c.settleWaitingChild(ctx, target, reason)
	if committed && err != nil {
		// Recovery can finish the tree now that this attempt released its Session.
		slog.ErrorContext(ctx, "runs: canceled child Run left its tree unsettled", telemetry.RunID(target.Run.ID()), telemetry.Error(err))
		c.admission.ReportUnsettled()
		return nil
	}
	return err
}

func (c *Cancellations) settleWaitingChild(ctx context.Context, target CancellationTarget, reason string) (committed bool, err error) {
	sess, err := c.sessionReader.Get(ctx, target.Root.SessionID())
	if err != nil {
		return false, err
	}
	runAdmission, ok, err := c.admission.AcquireRun(ctx, sess.ID(), sess.Workspace().Path())
	if err != nil {
		return false, err
	}
	if !ok {
		return false, errRunMoved
	}
	defer runAdmission.Discard()

	ctx, cancel := runCleanupContext(ctx)
	defer cancel()

	plan, err := c.planWaitingChildCancellation(ctx, target.Run.ID())
	if err != nil {
		return false, err
	}
	continuation, err := c.waitingChildCancellationContinuation(ctx, sess, plan)
	if err != nil {
		return false, err
	}
	request, err := continuation.cancelChild(plan.target.ID(), reason)
	if err != nil {
		return false, err
	}
	prepared, err := c.waitingSubtreeCancellationPreparer.PrepareWaitingSubtreeCancellation(ctx, request)
	if err != nil {
		return false, err
	}
	defer prepared.Change.Discard()

	state, err := plan.cancellation(prepared, reason, c.segments.publications.nowUTC())
	if err != nil {
		return false, err
	}
	if plan.staysWaiting() {
		state.CommitID = newRunCommitID()
		if err := c.commitWaitingChildCancellation(ctx, state); err != nil {
			return false, err
		}
		err = prepared.Change.Apply(ctx, WaitingSubtreeStaysWaiting)
	} else {
		committed, err = c.resumeAfterWaitingChildCancellation(ctx, sess, plan, state, prepared.Change, runAdmission)
		if !committed {
			return false, err
		}
	}
	c.publishWaitingChildCancellation(plan)
	if err != nil {
		return true, err
	}
	retireCtx, cancelRetirement := runCleanupContext(ctx)
	defer cancelRetirement()
	return true, c.acceptedSubtreeCancellations.DeleteSubtreeCancellation(retireCtx, plan.root.ID(), plan.target.ID())
}

func (c *Cancellations) waitingChildCancellationContinuation(
	ctx context.Context,
	sess session.Session,
	plan waitingCancellationPlan,
) (ExecutionContinuation, error) {
	checkpoint, err := c.checkpoints.ReadWaitingCheckpoint(ctx, plan.pending.Root().MemberID)
	if errors.Is(err, ErrExecutorStateLost) || errors.Is(err, ErrExecutorCheckpointNotFound) {
		slog.ErrorContext(ctx, "runs: waiting tree lost its execution state", telemetry.RunID(plan.root.ID()), telemetry.Error(err))
		if lostErr := c.terminations.CommitParkedTermination(
			ctx,
			plan.root.SessionID(),
			plan.pending,
			c.segments.publications.nowUTC(),
			rundomain.Lost{Loss: rundomain.Loss{Reason: rundomain.LossWaitingStateUnavailable}},
		); lostErr != nil {
			return ExecutionContinuation{}, errors.Join(
				err,
				fmt.Errorf("runs: recover lost waiting tree %q: %w", plan.root.ID(), lostErr),
			)
		}
		return ExecutionContinuation{}, errRunMoved
	}
	if err != nil {
		return ExecutionContinuation{}, err
	}
	return waitingContinuationFromPending(plan.pending, checkpoint, plan.parkedRuns, sess)
}

func (c *Cancellations) commitWaitingChildCancellation(ctx context.Context, state waitingSubtreeCancellationState) error {
	commit, err := newWaitingSubtreeCancellationCommit(state)
	if err != nil {
		return err
	}
	return c.waitingSubtreeCancellations.CommitWaitingSubtreeCancellation(ctx, commit)
}

func (c *Cancellations) resumeAfterWaitingChildCancellation(
	ctx context.Context,
	sess session.Session,
	plan waitingCancellationPlan,
	state waitingSubtreeCancellationState,
	change WaitingSubtreeChange,
	runAdmission ownership.RunAdmission,
) (committed bool, err error) {
	continuation, err := plan.treeContinuation()
	if err != nil {
		return false, err
	}
	_, err = c.segments.openSegment(ctx, segmentSpec{
		RunID:        plan.root.ID(),
		SegmentID:    c.segments.newSegmentID(),
		SessionID:    plan.root.SessionID(),
		WorkspaceCWD: sess.Workspace().Path(),
		Isolated:     sess.Isolated(),
		ExecutorID:   plan.pending.ExecutorID,
		admission:    runAdmission,
		Opening: treeResumption{Continuation: continuation, CommitOpening: func(commitCtx context.Context, opening OpeningCommit) error {
			resume, ok := opening.Resume()
			if !ok {
				return errors.New("runs: waiting child cancellation requires a resumed tree")
			}
			state.CommitID, state.Resume, state.OpeningEvents = opening.CommitID(), &resume, opening.Events()
			err := c.commitWaitingChildCancellation(commitCtx, state)
			committed = err == nil
			return err
		}},
		BeginExecution: func(beginCtx context.Context) error {
			if err := change.Apply(beginCtx, WaitingSubtreeResumesRunning); err != nil {
				return fmt.Errorf("runs: resume root Run %q after canceling child Run %q: %w", plan.root.ID(), plan.target.ID(), err)
			}
			return nil
		},
	})
	return committed, err
}

func (c *Cancellations) publishWaitingChildCancellation(
	plan waitingCancellationPlan,
) {
	affected := make([]identity.RunID, 0, len(plan.targetSubtree)+len(plan.survivingRuns)+2)
	seen := make(map[identity.RunID]struct{}, cap(affected))
	appendRunID := func(runID identity.RunID) {
		if runID.IsZero() {
			return
		}
		if _, duplicate := seen[runID]; duplicate {
			return
		}
		seen[runID] = struct{}{}
		affected = append(affected, runID)
	}
	for _, member := range plan.targetSubtree {
		appendRunID(member.ID())
	}
	appendRunID(plan.target.Lineage().ParentRunID())
	if !plan.staysWaiting() {
		for _, continuation := range plan.survivingContinuations {
			appendRunID(continuation.RunID)
		}
	}
	appendRunID(plan.root.ID())
	c.segments.publications.publishWaitingSubtreeCanceled(
		plan.root.SessionID(),
		plan.root.ID(),
		affected,
	)
}

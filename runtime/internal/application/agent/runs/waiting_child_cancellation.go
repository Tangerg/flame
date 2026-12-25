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
	member, _ := plan.pending.continuationForRun(target.Run.ID())
	request, err := newWaitingSubtreeCancellationRequest(continuation, member.MemberID, reason)
	if err != nil {
		return false, fmt.Errorf("runs: prepare waiting child cancellation request: %w", err)
	}
	prepared, err := c.waitingSubtreeCancellationPreparer.PrepareWaitingSubtreeCancellation(ctx, request)
	if err != nil {
		return false, err
	}
	defer func() {
		if err := prepared.Discard(); err != nil {
			slog.ErrorContext(ctx, "runs: discard waiting subtree change failed", telemetry.RunID(target.Run.ID()), telemetry.Error(err))
		}
	}()

	transformation, err := prepareWaitingCancellationTransformation(
		plan,
		reason,
		c.segments.publications.nowUTC(),
		prepared,
	)
	if err != nil {
		return false, err
	}
	if plan.staysWaiting() {
		committed, err = c.commitWaitingChildCancellation(ctx, plan, transformation, prepared)
	} else {
		committed, err = c.resumeAfterWaitingChildCancellation(ctx, sess, plan, transformation, prepared, runAdmission)
	}
	if !committed {
		return false, err
	}
	c.publishWaitingChildCancellation(plan)
	if err != nil {
		return true, err
	}
	return true, c.acceptedSubtreeCancellations.DeleteSubtreeCancellation(ctx, plan.root.ID(), plan.target.ID())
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

func (c *Cancellations) commitWaitingChildCancellation(
	ctx context.Context,
	plan waitingCancellationPlan,
	transformation waitingCancellationTransformation,
	change waitingSubtreeChange,
) (committed bool, err error) {
	durable, err := newWaitingSubtreeCancellationCommit(transformation.commitState(plan.waitingCancellationTree, newRunCommitID()))
	if err != nil {
		return false, err
	}
	if err := c.waitingSubtreeCancellations.CommitWaitingSubtreeCancellation(ctx, durable); err != nil {
		return false, err
	}
	return true, change.Apply(WaitingSubtreeStaysWaiting)
}

func (c *Cancellations) resumeAfterWaitingChildCancellation(
	ctx context.Context,
	sess session.Session,
	plan waitingCancellationPlan,
	transformation waitingCancellationTransformation,
	change waitingSubtreeChange,
	runAdmission ownership.RunAdmission,
) (committed bool, err error) {
	_, err = c.segments.openSegment(ctx, segmentSpec{
		RunID:        plan.root.ID(),
		SegmentID:    c.segments.newSegmentID(),
		SessionID:    plan.root.SessionID(),
		WorkspaceCWD: sess.Workspace().Path(),
		Isolated:     sess.Isolated(),
		ExecutorID:   plan.pending.ExecutorID,
		admission:    runAdmission,
		Opening: treeResumption{Continuation: transformation.continuation, CommitOpening: func(commitCtx context.Context, opening OpeningCommit) error {
			_, admitting := opening.Admission()
			resume, resuming := opening.Resume()
			if admitting || !resuming {
				return errors.New("runs: waiting child continuation produced an invalid opening disposition")
			}
			state := transformation.commitState(plan.waitingCancellationTree, opening.CommitID())
			state.Resume, state.OpeningEvents = &resume, opening.Events()
			durable, err := newWaitingSubtreeCancellationCommit(state)
			if err != nil {
				return err
			}
			err = c.waitingSubtreeCancellations.CommitWaitingSubtreeCancellation(commitCtx, durable)
			committed = err == nil
			return err
		}},
		BeginExecution: func(beginCtx context.Context) error {
			if err := change.Apply(WaitingSubtreeResumesRunning); err != nil {
				return fmt.Errorf(
					"runs: apply committed cancellation of waiting child Run %q in root Run %q: %w",
					plan.target.ID(),
					plan.root.ID(),
					err,
				)
			}
			if err := change.Continue(beginCtx); err != nil {
				return fmt.Errorf(
					"runs: continue root Run %q after canceling final waiting child Run %q: %w",
					plan.root.ID(),
					plan.target.ID(),
					err,
				)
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

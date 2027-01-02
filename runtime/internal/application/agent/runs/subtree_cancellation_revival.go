package runs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

func (c *Cancellations) ReviveAcceptedSubtreeCancellations(ctx context.Context) error {
	roots, err := c.acceptedSubtreeCancellations.ListSubtreeCancellationRoots(ctx)
	if err != nil {
		return err
	}
	for _, root := range roots {
		if c.segments.registry.owner(root.RunID) != nil {
			continue
		}
		err := c.reviveAcceptedSubtreeCancellation(ctx, root)
		switch {
		case err == nil, errors.Is(err, run.ErrSessionBusy), errors.Is(err, ErrOriginalSourcePending):
			continue
		default:
			return fmt.Errorf("runs: revive accepted cancellation in root %q: %w", root.RunID, err)
		}
	}
	return nil
}

func (c *Cancellations) reviveAcceptedSubtreeCancellation(ctx context.Context, root ExecutionRoot) (err error) {
	sess, err := c.sessionReader.Get(ctx, root.SessionID)
	if err != nil {
		return err
	}
	admission, acquired, err := c.admission.AcquireRecoveryRun(ctx, sess.ID(), sess.Workspace().Path())
	if err != nil {
		return err
	}
	if !acquired {
		return run.ErrSessionBusy
	}
	defer admission.Discard()
	accepted, found, err := c.acceptedSubtreeCancellations.FindSubtreeCancellation(ctx, root.RunID)
	if err != nil || !found {
		return err
	}
	revival, err := c.acceptedSubtreeRevival(ctx, accepted, sess)
	if err != nil {
		return err
	}
	disposition := accepted.Disposition()
	recovered, err := c.subtreeCancellationRestorer.StageAcceptedSubtreeCancellation(ctx, revival.request, disposition)
	switch {
	case errors.Is(err, ErrSubtreeCancellationReleased):
		return revival.retire(ctx, c.acceptedSubtreeCancellations)
	case errors.Is(err, ErrExecutorStateLost):
		slog.WarnContext(ctx, "runs: accepted child cancellation cannot restore the original tree",
			telemetry.RunID(root.RunID), telemetry.Error(err))
		return revival.retire(ctx, c.acceptedSubtreeCancellations)
	case err != nil:
		return err
	}

	staged := ownStagedExecution(c.releases, revival.request.ExecutorRef())
	defer func() { err = staged.abandon(ctx, err, "staged subtree cancellation") }()
	if disposition == WaitingSubtreeStaysWaiting {
		if err := c.reviveWaitingSubtreeCancellation(ctx, revival, recovered); err != nil {
			return err
		}
		staged.transfer()
	} else if err := c.reviveRunningSubtreeCancellation(ctx, revival, admission, recovered, staged); err != nil {
		return err
	}
	return revival.retire(ctx, c.acceptedSubtreeCancellations)
}

type acceptedSubtreeRevival struct {
	accepted AcceptedSubtreeCancellation
	session  session.Session
	tree     []run.Run
	request  WaitingSubtreeCancellationRequest
}

func (r acceptedSubtreeRevival) retire(ctx context.Context, store acceptedSubtreeCancellationStore) error {
	return store.DeleteSubtreeCancellation(ctx, r.accepted.RootRunID(), r.accepted.TargetRunID)
}

func (c *Cancellations) acceptedSubtreeRevival(ctx context.Context, accepted AcceptedSubtreeCancellation, sess session.Session) (acceptedSubtreeRevival, error) {
	tree, err := c.runs.Tree(ctx, accepted.RootRunID())
	if err != nil {
		return acceptedSubtreeRevival{}, err
	}
	original, err := accepted.Pending.beforeCancellation(tree)
	if err != nil {
		return acceptedSubtreeRevival{}, err
	}
	ending, _ := original[accepted.TargetRunID].Ending()
	canceled, ok := ending.(run.Canceled)
	if !ok {
		return acceptedSubtreeRevival{}, errors.New("accepted cancellation target is missing its terminal decision")
	}
	checkpoint, err := c.checkpoints.LoadCheckpoint(ctx, accepted.RootRunID())
	if err != nil {
		return acceptedSubtreeRevival{}, err
	}
	continuation, err := accepted.Pending.execution(sess, checkpoint, original)
	if err != nil {
		return acceptedSubtreeRevival{}, err
	}
	request, err := continuation.cancelChild(accepted.TargetRunID, canceled.Detail)
	if err != nil {
		return acceptedSubtreeRevival{}, err
	}
	if err := c.releases.Release(ctx, request.ExecutorRef()); err != nil && !errors.Is(err, ErrExecutorNotLive) {
		return acceptedSubtreeRevival{}, fmt.Errorf("retire original executor before accepted cancellation revival: %w", err)
	}
	return acceptedSubtreeRevival{accepted: accepted, session: sess, tree: tree, request: request}, nil
}

func (c *Cancellations) reviveWaitingSubtreeCancellation(ctx context.Context, revival acceptedSubtreeRevival, recovered RecoveredSubtreeCancellation) error {
	pending, found, err := c.interrupts.Get(ctx, revival.accepted.RootRunID())
	if err != nil {
		return err
	}
	if !found {
		return errors.New("accepted waiting cancellation lost its surviving boundary")
	}
	if err := validatePendingRunTree(pending, revival.tree); err != nil {
		return err
	}
	return recovered.Settle(ctx)
}

func (c *Cancellations) reviveRunningSubtreeCancellation(
	ctx context.Context,
	revival acceptedSubtreeRevival,
	admission ownership.RunAdmission,
	recovered RecoveredSubtreeCancellation,
	staged *stagedExecutionHandoff,
) error {
	accepted, sess := revival.accepted, revival.session
	tree, err := acceptedRunTree(sess.ID(), accepted.RootRunID(), accepted.Segments, revival.tree)
	if err != nil {
		return err
	}
	items, err := accepted.Pending.readItems(ctx, c.items)
	if err != nil {
		return err
	}
	var running []Continuation
	for _, member := range accepted.Pending.record.Continuations {
		if _, active := tree.runsByID[member.RunID]; active {
			running = append(running, member)
		}
	}
	handoff := &treeContinuation{
		continuationMembers: continuationMembers{postorder: running, runs: tree.runsByID}, items: items,
	}
	_, err = c.segments.openSegment(ctx, segmentSpec{
		segmentScope: segmentScope{
			RunID: tree.root.ID(), SegmentID: tree.root.ActiveSegmentID(), SessionID: sess.ID(),
			Workspace: sess.Workspace(), Isolated: sess.Isolated(), ExecutorID: staged.ref.ExecutorID,
			admission: admission,
		},
		Opening: treeResumption{Continuation: handoff}, staged: staged,
		BeginExecution: recovered.Settle,
	})
	return err
}

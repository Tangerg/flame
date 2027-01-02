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
	accepted, err := c.acceptedSubtreeCancellations.ListSubtreeCancellations(ctx)
	if err != nil {
		return err
	}
	for _, value := range accepted {
		if c.segments.registry.owner(value.RootRunID()) != nil {
			continue
		}
		err := c.reviveAcceptedSubtreeCancellation(ctx, value)
		switch {
		case err == nil, errors.Is(err, run.ErrSessionBusy), errors.Is(err, ErrOriginalSourcePending):
			continue
		default:
			return fmt.Errorf("runs: revive accepted cancellation of %q: %w", value.TargetRunID, err)
		}
	}
	return nil
}

func (c *Cancellations) reviveAcceptedSubtreeCancellation(ctx context.Context, accepted AcceptedSubtreeCancellation) (err error) {
	sess, err := c.sessionReader.Get(ctx, accepted.SessionID)
	if err != nil {
		return err
	}
	admission, acquired, err := c.admission.AcquireRun(ctx, sess.ID(), sess.Workspace().Path())
	if err != nil {
		return err
	}
	if !acquired {
		return run.ErrSessionBusy
	}
	defer admission.Discard()
	retained, err := c.acceptedSubtreeCancellations.SubtreeCancellations(ctx, accepted.RootRunID())
	if err != nil {
		return err
	}
	if len(retained) == 0 || retained[0].TargetRunID != accepted.TargetRunID {
		return nil
	}
	revival, err := c.acceptedSubtreeRevival(ctx, retained[0], sess)
	if err != nil {
		return err
	}
	if revival.root.State().IsTerminal() {
		ref := ExecutorRef{SessionID: revival.accepted.SessionID, ExecutorID: revival.accepted.Pending.record.ExecutorID}
		if err := c.releaseExecutor(ctx, ref); err != nil {
			return err
		}
		return revival.retire(ctx, c.acceptedSubtreeCancellations)
	}
	if err := c.prepareAcceptedSubtreeRevival(ctx, &revival); err != nil {
		return err
	}
	disposition := revival.accepted.Disposition()
	recovered, err := c.subtreeCancellationRestorer.StageAcceptedSubtreeCancellation(ctx, revival.request, disposition)
	switch {
	case errors.Is(err, ErrSubtreeCancellationReleased):
		return revival.retire(ctx, c.acceptedSubtreeCancellations)
	case errors.Is(err, ErrExecutorStateLost):
		slog.WarnContext(ctx, "runs: accepted child cancellation cannot restore the original tree",
			telemetry.RunID(revival.root.ID()), telemetry.Error(err))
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
	root     run.Run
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
	root, found := runByID(tree, accepted.RootRunID())
	if !found {
		return acceptedSubtreeRevival{}, errors.New("accepted cancellation root is missing")
	}
	return acceptedSubtreeRevival{accepted: accepted, session: sess, tree: tree, root: root}, nil
}

func (c *Cancellations) prepareAcceptedSubtreeRevival(ctx context.Context, revival *acceptedSubtreeRevival) error {
	accepted := revival.accepted
	target, found := runByID(revival.tree, accepted.TargetRunID)
	ending, _ := target.Ending()
	canceled, decided := ending.(run.Canceled)
	if !found || !decided || target.Lineage().IsRoot() || target.RootID() != revival.root.ID() {
		return errors.New("accepted cancellation target is missing its terminal decision")
	}
	rootMember := accepted.Pending.Root()
	checkpoint, err := c.checkpoints.LoadCheckpoint(ctx, rootMember.RunID)
	if err != nil {
		return err
	}
	continuation, err := executionContinuationFromPending(accepted.Pending, checkpoint, revival.tree, revival.session)
	if err != nil {
		return err
	}
	revival.request, err = continuation.cancelChild(accepted.TargetRunID, canceled.Detail)
	if err != nil {
		return err
	}
	if err := c.releases.Release(ctx, revival.request.ExecutorRef()); err != nil && !errors.Is(err, ErrExecutorNotLive) {
		return fmt.Errorf("retire original executor before accepted cancellation revival: %w", err)
	}
	return nil
}

func (c *Cancellations) reviveWaitingSubtreeCancellation(ctx context.Context, revival acceptedSubtreeRevival, recovered RecoveredSubtreeCancellation) error {
	pending, found, err := c.interrupts.Get(ctx, revival.root.ID())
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
	accepted, sess, root := revival.accepted, revival.session, revival.root
	if err := validateAcceptedSegments(sess.ID(), accepted.Segments, revival.tree); err != nil {
		return err
	}
	items, err := accepted.Pending.readItems(ctx, c.items)
	if err != nil {
		return err
	}
	members := parkedRunsByID(revival.tree)
	var running []Continuation
	for _, member := range accepted.Pending.record.Continuations {
		if current, found := members[member.RunID]; found && current.State() == run.Running {
			running = append(running, member)
		}
	}
	handoff, err := newTreeContinuation(treeContinuation{
		rootRunID: root.ID(), runs: members, items: items, continuations: running,
	})
	if err != nil {
		return err
	}
	_, err = c.segments.openSegment(ctx, segmentSpec{
		segmentScope: segmentScope{
			RunID: root.ID(), SegmentID: root.ActiveSegmentID(), SessionID: sess.ID(),
			Workspace: sess.Workspace(), Isolated: sess.Isolated(), ExecutorID: staged.ref.ExecutorID,
			admission: admission,
		},
		Opening: treeResumption{Continuation: handoff}, staged: staged,
		BeginExecution: recovered.Settle,
	})
	return err
}

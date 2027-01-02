package runs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func (r *Recovery) reviveAccepted(ctx context.Context) error {
	roots, err := r.accepted.ListRoots(ctx)
	if err != nil {
		return fmt.Errorf("runs: list accepted transitions: %w", err)
	}
	for _, root := range roots {
		err := r.reviveTransition(ctx, root)
		if err != nil && !errors.Is(err, ErrOriginalSourcePending) {
			return fmt.Errorf("runs: revive accepted transition %q: %w", root.RunID, err)
		}
	}
	return nil
}

func (r *Recovery) reviveTransition(ctx context.Context, root ExecutionRoot) error {
	owner, err := r.claimRun(ctx, root)
	if err != nil || owner == nil {
		return err
	}
	defer owner.admission.Discard()
	transition, found, err := r.accepted.Find(ctx, root.RunID)
	if err != nil || !found {
		return err
	}
	switch value := transition.(type) {
	case AcceptedSubtreeCancellation:
		return r.cancellations.reviveAcceptedSubtreeCancellation(ctx, owner, value)
	case AcceptedContinuation:
		err := r.coordinator.reviveAcceptedContinuation(ctx, owner, value)
		if lost, ok := errors.AsType[unrestorableError](err); ok {
			slog.WarnContext(ctx, "runs: accepted continuation is not restorable", telemetry.RunID(root.RunID), telemetry.Error(lost.cause))
			return r.accepted.Delete(ctx, root.RunID)
		}
		return err
	default:
		return fmt.Errorf("unknown accepted transition %T", transition)
	}
}

func (c *Coordinator) reviveAcceptedContinuation(ctx context.Context, owner *recoveringRun, accepted AcceptedContinuation) (err error) {
	sess := owner.session
	values, err := c.runs.Tree(ctx, accepted.RootRunID())
	if err != nil {
		return err
	}
	resumption, err := c.restoreAccepted(ctx, accepted, sess, values)
	if err != nil {
		return err
	}
	start, err := c.continuation.StageAcceptedContinuation(ctx, resumption.request)
	if errors.Is(err, ErrExecutorStateLost) || errors.Is(err, ErrInvalidExecutorCheckpoint) {
		return unrestorableError{err}
	}
	if err != nil {
		return err
	}
	root := resumption.continuation.Root()
	staged := ownStagedExecution(c.segments.releases, start.Ref)
	defer func() { err = staged.abandon(ctx, err, "staged continuation") }()
	_, err = c.segments.openSegment(ctx, segmentSpec{
		segmentScope: segmentScope{
			RunID: root.ID(), SegmentID: root.ActiveSegmentID(), SessionID: accepted.SessionID,
			Workspace: sess.Workspace(), Isolated: sess.Isolated(), ExecutorID: start.Ref.ExecutorID,
			admission: owner.admission,
		},
		staged:         staged,
		Opening:        treeResumption{Continuation: resumption.continuation},
		BeginExecution: start.Begin,
	})
	return err
}

type unrestorableError struct{ cause error }

func (e unrestorableError) Error() string { return e.cause.Error() }
func (e unrestorableError) Unwrap() error { return e.cause }

type acceptedResumption struct {
	request      ContinuationRequest
	continuation *treeContinuation
}

func (c *Coordinator) restoreAccepted(ctx context.Context, accepted AcceptedContinuation, sess session.Session, values []run.Run) (acceptedResumption, error) {
	tree, err := acceptedRunTree(sess.ID(), accepted.RootRunID(), accepted.Segments, values)
	if err != nil {
		return acceptedResumption{}, unrestorableError{err}
	}
	if err := accepted.Pending.checkCapabilities(tree.root); err != nil {
		return acceptedResumption{}, unrestorableError{err}
	}
	items, err := accepted.Pending.readItems(ctx, c.items)
	if err != nil {
		return acceptedResumption{}, err
	}
	answers, err := accepted.Pending.settledAnswers(accepted.SessionID, items)
	if err != nil {
		return acceptedResumption{}, unrestorableError{err}
	}
	input, err := c.acceptedInput(ctx, accepted)
	if err != nil {
		return acceptedResumption{}, err
	}
	checkpoint, err := c.checkpoints.LoadCheckpoint(ctx, tree.root.ID())
	if errors.Is(err, ErrExecutorCheckpointNotFound) || errors.Is(err, ErrInvalidExecutorCheckpoint) {
		return acceptedResumption{}, unrestorableError{err}
	}
	if err != nil {
		return acceptedResumption{}, err
	}
	execution, err := accepted.Pending.execution(sess, checkpoint, tree.runsByID)
	if err != nil {
		return acceptedResumption{}, unrestorableError{err}
	}
	continuation := &treeContinuation{
		continuationMembers: execution.continuationMembers, answered: accepted.Pending.record.Interrupts, items: items,
	}
	return acceptedResumption{
		request:      ContinuationRequest{Execution: execution, Answers: answers, Input: input},
		continuation: continuation,
	}, nil
}

func (c *Coordinator) acceptedInput(ctx context.Context, accepted AcceptedContinuation) (*ResumeInput, error) {
	if accepted.InputItemID.IsZero() {
		return nil, nil
	}
	item, found, err := c.items.Item(ctx, accepted.InputItemID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, unrestorableError{errors.New("runs: accepted input item is missing")}
	}
	message, isUserMessage := item.BodyView().(transcript.UserMessageBody)
	if !isUserMessage || message.Origin != transcript.UserInputResume || item.SessionID() != accepted.SessionID || item.RunID() != accepted.RootRunID() {
		return nil, unrestorableError{errors.New("runs: accepted input item has another kind or owner")}
	}
	input, err := newResumeInput(item.ID(), message.Content)
	if err != nil {
		return nil, unrestorableError{err}
	}
	return &input, nil
}

func acceptedRunTree(sessionID identity.SessionID, rootID identity.RunID, segments []AcceptedSegment, values []run.Run) (activeTree, error) {
	tree, err := newActiveTree(rootID, values)
	if err != nil {
		return activeTree{}, err
	}
	if tree.root.SessionID() != sessionID || len(tree.runsByID) != len(segments) {
		return activeTree{}, errors.New("runs: accepted continuation member set changed")
	}
	for index, runID := range tree.topology.Postorder() {
		segment := segments[index]
		if segment.RunID != runID || !tree.runsByID[runID].Executes(segment.SegmentID) {
			return activeTree{}, errors.New("runs: accepted continuation segment changed")
		}
	}
	return tree, nil
}

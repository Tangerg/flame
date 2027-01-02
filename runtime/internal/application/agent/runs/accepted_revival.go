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

func (c *Coordinator) ReviveAcceptedContinuations(ctx context.Context) (bool, error) {
	accepted, err := c.acceptedContinuations.List(ctx)
	if err != nil {
		return false, fmt.Errorf("runs: list accepted continuations: %w", err)
	}
	var pending bool
	for _, value := range accepted {
		if c.segments.registry.owner(value.RootRunID()) != nil {
			continue
		}
		err := c.reviveAcceptedContinuation(ctx, value.SessionID, value.RootRunID())
		switch {
		case err == nil:
		case errors.Is(err, ErrOriginalSourcePending), errors.Is(err, ErrAdmissionBusy):
			pending = true
		default:
			return false, fmt.Errorf("runs: revive accepted continuation %q: %w", value.RootRunID(), err)
		}
	}
	return pending, nil
}

func (c *Coordinator) reviveAcceptedContinuation(ctx context.Context, sessionID identity.SessionID, rootRunID identity.RunID) (err error) {
	sess, err := c.sessionReader.Get(ctx, sessionID)
	if err != nil {
		return err
	}
	admission, acquired, err := c.admission.AcquireRun(ctx, sessionID, sess.Workspace().Path())
	if err != nil {
		return err
	}
	if !acquired {
		return ErrAdmissionBusy
	}
	defer admission.Discard()
	accepted, found, err := c.acceptedContinuations.Find(ctx, rootRunID)
	if err != nil || !found {
		return err
	}
	values, err := c.runs.Tree(ctx, rootRunID)
	if err != nil {
		return err
	}
	root, found := runByID(values, rootRunID)
	if !found {
		return errors.New("accepted continuation root is missing")
	}
	if root.State().IsTerminal() {
		return c.acceptedContinuations.Delete(ctx, accepted.RootRunID())
	}
	resumption, err := c.restoreAccepted(ctx, accepted, sess, root, values)
	if lost, ok := errors.AsType[unrestorableError](err); ok {
		return c.retireUnrestorableAccepted(ctx, accepted, lost.cause)
	}
	if err != nil {
		return err
	}
	start, err := c.continuation.StageAcceptedContinuation(ctx, resumption.request)
	if errors.Is(err, ErrExecutorStateLost) || errors.Is(err, ErrInvalidExecutorCheckpoint) {
		return c.retireUnrestorableAccepted(ctx, accepted, err)
	}
	if err != nil {
		return err
	}
	staged := ownStagedExecution(c.segments.releases, start.Ref)
	defer func() { err = staged.abandon(ctx, err, "staged continuation") }()
	_, err = c.segments.openSegment(ctx, segmentSpec{
		segmentScope: segmentScope{
			RunID: root.ID(), SegmentID: root.ActiveSegmentID(), SessionID: accepted.SessionID,
			Workspace: sess.Workspace(), Isolated: sess.Isolated(), ExecutorID: start.Ref.ExecutorID,
			admission: admission,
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

func (c *Coordinator) restoreAccepted(ctx context.Context, accepted AcceptedContinuation, sess session.Session, root run.Run, values []run.Run) (acceptedResumption, error) {
	tree, err := acceptedRunTree(accepted.SessionID, root.ID(), accepted.Segments, values)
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
	input, err := c.acceptedInput(ctx, accepted, root.ID())
	if err != nil {
		return acceptedResumption{}, err
	}
	checkpoint, err := c.checkpoints.LoadCheckpoint(ctx, root.ID())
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

func (c *Coordinator) acceptedInput(ctx context.Context, accepted AcceptedContinuation, rootRunID identity.RunID) (*ResumeInput, error) {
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
	if !isUserMessage || message.Origin != transcript.UserInputResume || item.SessionID() != accepted.SessionID || item.RunID() != rootRunID {
		return nil, unrestorableError{errors.New("runs: accepted input item has another kind or owner")}
	}
	input, err := newResumeInput(item.ID(), message.Content)
	if err != nil {
		return nil, unrestorableError{err}
	}
	return &input, nil
}

func (c *Coordinator) retireUnrestorableAccepted(ctx context.Context, accepted AcceptedContinuation, cause error) error {
	slog.WarnContext(ctx, "runs: accepted continuation is not restorable", telemetry.RunID(accepted.RootRunID()), telemetry.Error(cause))
	return c.acceptedContinuations.Delete(ctx, accepted.RootRunID())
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

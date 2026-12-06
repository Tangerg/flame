package runs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

func (c *Coordinator) ReviveAcceptedContinuations(ctx context.Context) (bool, error) {
	accepted, err := c.acceptedContinuations.List(ctx)
	if err != nil {
		return false, fmt.Errorf("runs: list accepted continuations: %w", err)
	}
	var pending bool
	for _, value := range accepted {
		if _, live := c.segments.registry.Running(value.RootRunID()); live {
			continue
		}
		err := c.reviveAcceptedContinuation(ctx, value.SessionID, value.RootRunID())
		switch {
		case err == nil:
		case errors.Is(err, ErrOriginalSourcePending), errors.Is(err, ErrRunAdmissionBusy):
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
		return ErrRunAdmissionBusy
	}
	defer admission.Release()
	accepted, found, err := c.acceptedContinuations.Find(ctx, rootRunID)
	if err != nil || !found {
		return err
	}
	values, err := c.runs.Tree(ctx, rootRunID)
	if err != nil {
		return err
	}
	root, found := parkedRoot(rootRunID, values)
	if !found {
		return errors.New("runs: accepted continuation root is missing")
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
	ref, err := c.continuation.StageAcceptedContinuation(ctx, resumption.waiting)
	if errors.Is(err, ErrExecutorStateLost) || errors.Is(err, ErrInvalidExecutorCheckpoint) {
		return c.retireUnrestorableAccepted(ctx, accepted, err)
	}
	if err != nil {
		return err
	}
	staged := ownStagedExecution(c.segments.releases, ref)
	defer func() { err = staged.abandon(ctx, err, "staged continuation") }()
	_, err = c.segments.openSegment(ctx, segmentSpec{
		RunID: root.ID(), SegmentID: root.ActiveSegmentID(), SessionID: accepted.SessionID,
		WorkspaceCWD: sess.Workspace().Path(), Isolated: sess.Isolated(), ExecutorID: ref.ExecutorID,
		admission: &admission, staged: staged,
		Opening: treeResumption{Continuation: resumption.continuation},
		BeginExecution: func(beginCtx context.Context) error {
			return c.continuation.BeginContinuation(beginCtx, ref, resumption.answers, resumption.input)
		},
	})
	return err
}

type unrestorableError struct{ cause error }

func (e unrestorableError) Error() string { return e.cause.Error() }
func (e unrestorableError) Unwrap() error { return e.cause }

type acceptedResumption struct {
	answers      []InterruptAnswer
	input        *ResumeInput
	waiting      ExecutionContinuation
	continuation *treeContinuation
}

func (c *Coordinator) restoreAccepted(ctx context.Context, accepted AcceptedContinuation, sess session.Session, root run.Run, values []run.Run) (acceptedResumption, error) {
	if err := validateAcceptedSegments(accepted.SessionID, accepted.Segments, values); err != nil {
		return acceptedResumption{}, unrestorableError{err}
	}
	items, err := pendingItems(ctx, c.items, accepted.Pending)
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
	member, _ := accepted.Pending.RootContinuation()
	checkpoint, err := c.checkpoints.ReadWaitingCheckpoint(ctx, member.MemberID)
	if errors.Is(err, ErrExecutorCheckpointNotFound) || errors.Is(err, ErrInvalidExecutorCheckpoint) {
		return acceptedResumption{}, unrestorableError{err}
	}
	if err != nil {
		return acceptedResumption{}, err
	}
	waiting, err := waitingContinuationFromPending(accepted.Pending, checkpoint, values, sess)
	if err != nil {
		return acceptedResumption{}, unrestorableError{err}
	}
	continuation, err := treeContinuationForAnswers(accepted.Pending, values, items)
	if err != nil {
		return acceptedResumption{}, unrestorableError{err}
	}
	_, err = c.continuation.PrepareContinuation(ctx, waiting, answers, nil)
	if errors.Is(err, ErrExecutorStateLost) || errors.Is(err, ErrInvalidExecutorCheckpoint) {
		return acceptedResumption{}, unrestorableError{err}
	}
	if err != nil {
		return acceptedResumption{}, err
	}
	return acceptedResumption{answers: answers, input: input, waiting: waiting, continuation: continuation}, nil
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
		return nil, unrestorableError{errors.New("runs: accepted input Item is missing")}
	}
	message, isUserMessage := item.Body().(transcript.UserMessageBody)
	if !isUserMessage || message.Origin != transcript.UserInputResume || item.SessionID() != accepted.SessionID || item.RunID() != rootRunID {
		return nil, unrestorableError{errors.New("runs: accepted input Item has another kind or owner")}
	}
	input, err := NewResumeInput(item.ID(), message.Content)
	if err != nil {
		return nil, unrestorableError{err}
	}
	return &input, nil
}

func (c *Coordinator) retireUnrestorableAccepted(ctx context.Context, accepted AcceptedContinuation, cause error) error {
	slog.WarnContext(ctx, "runs: accepted continuation is not restorable", telemetry.RunID(accepted.RootRunID()), telemetry.Error(cause))
	return c.acceptedContinuations.Delete(ctx, accepted.RootRunID())
}

func validateAcceptedSegments(sessionID identity.SessionID, segments []AcceptedSegment, values []run.Run) error {
	active := make(map[identity.RunID]run.Run)
	for _, value := range values {
		if !value.State().IsTerminal() {
			active[value.ID()] = value
		}
	}
	if len(active) != len(segments) {
		return errors.New("runs: accepted continuation member set changed")
	}
	for _, segment := range segments {
		value, found := active[segment.RunID]
		if !found || value.SessionID() != sessionID || !value.Executes(segment.SegmentID) {
			return errors.New("runs: accepted continuation segment changed")
		}
	}
	return nil
}

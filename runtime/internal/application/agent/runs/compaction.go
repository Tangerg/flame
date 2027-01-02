package runs

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/sdk/go/identity"
	scoperun "github.com/Tangerg/scope/agent/run"
)

var ErrNothingToCompact = errors.New("runs: the session has no conversation to compact")

// Preparation borrows the admitted conversation. Only the committed Run
// may start the model call, using the Segment's cancellation context.
type ContextCompactor interface {
	PrepareCompaction(input ContextCompaction, history conversation.View) (CompactionWork, error)
}

type CompactionWork func(context.Context) (conversation.Compaction, error)

type ContextCompaction struct {
	ExecutionScope
	run.CompactionRequest
	RunID identity.RunID
}

type CompactCommand struct {
	SessionID  identity.SessionID
	Basis      OpeningBasis
	Actor      *operation.Actor
	Direction  string
	Acceptance CommandIdentity
}

// Compact opens a Run whose only work is the summary, so that the Session has
// one place for its progress, its stop and what it cost.
func (o *Openings) Compact(ctx context.Context, cmd CompactCommand) error {
	request, err := run.NewCompactionRequest(cmd.Direction)
	if err := errors.Join(err, cmd.SessionID.Validate(), cmd.Acceptance.Validate()); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidStart, err)
	}
	release, err := o.startAdmissions.Acquire(ctx, cmd.Acceptance.Key)
	if err != nil {
		return err
	}
	defer release()
	if _, found, err := lookupAcceptedCommand(ctx, o.commandAcceptances, cmd.Acceptance, CommandCompactionOpening); err != nil || found {
		return err
	}
	sess, err := o.sessionReader.Get(ctx, cmd.SessionID)
	if err != nil {
		return err
	}
	if err := o.sessionCreator.CheckProjectWork(ctx, sess.Project()); err != nil {
		return err
	}
	admission, err := o.claimFreshRun(ctx, sess.ID(), sess.Workspace().Path())
	if err != nil {
		return err
	}
	defer admission.Discard()

	history, err := o.conversation.View(ctx, sess.ID())
	if err != nil {
		return fmt.Errorf("runs: read conversation for session %q: %w", sess.ID(), err)
	}
	if len(history.Recent) == 0 {
		return ErrNothingToCompact
	}
	if err := o.sessionReader.RequireWorkspace(sess.Workspace()); err != nil {
		return err
	}
	scope := ExecutionScope{SessionID: sess.ID(), Workspace: sess.Workspace(), Project: sess.Project()}
	if err := o.workingContexts.AuthorizeCompaction(ctx, scope.SessionID, scope.Workspace); err != nil {
		return err
	}
	input := ContextCompaction{ExecutionScope: scope, CompactionRequest: request, RunID: NewRunID()}
	compact, err := o.compactor.PrepareCompaction(input, history)
	if err != nil {
		return err
	}
	root := ExecutionRoot{SessionID: input.SessionID, RunID: input.RunID}
	if _, err := o.segments.openSegment(ctx, segmentSpec{
		segmentScope: segmentScope{
			RunID: input.RunID, SegmentID: newSegmentID(), SessionID: sess.ID(),
			Workspace: sess.Workspace(), Isolated: sess.Isolated(),
			admission: admission,
		},
		Opening: rootOpening{
			ModelSelection: sess.Defaults().EffectiveModel(o.sessionCreator.DefaultModelSelection()),
			Basis:          &cmd.Basis, Actor: cmd.Actor, CreatedAt: time.Now().UTC(), Compaction: &request,
		},
		CommandAcceptance: &cmd.Acceptance,
		DetachActivation:  true,
		Work:              compactionEvents(root.MemberID(), compact),
	}); err != nil {
		return o.resolveOpeningError(ctx, sess.ID(), err)
	}
	return nil
}

func compactionEvents(member scoperun.ProcessID, compact CompactionWork) func(context.Context) iter.Seq[ExecutorEvent] {
	return func(ctx context.Context) iter.Seq[ExecutorEvent] {
		return func(yield func(ExecutorEvent) bool) {
			compacted, err := compact(ctx)
			if err == nil {
				err = yieldFact(ctx, yield, member, CompactionCompleted{Compaction: compacted})
			}
			// After a stop the Segment already knows how its Run ends.
			if err != nil && ctx.Err() == nil {
				yield(ExecutorEvent{MemberID: member, Payload: ExecutorFailed{
					Cause: err, ModelFailures: map[scoperun.ProcessID]run.Failure{member: ModelFailure(err)},
				}})
			}
		}
	}
}

// The Segment reads these events on the goroutine that commits them, so the
// fact has its receipt when yield returns.
func yieldFact(ctx context.Context, yield func(ExecutorEvent) bool, member scoperun.ProcessID, fact ExecutionFact) error {
	event, receipt, err := NewExecutionFactEvent(member, fact)
	if err != nil {
		return err
	}
	yield(event)
	_, err = receipt.Await(context.WithoutCancel(ctx))
	return err
}

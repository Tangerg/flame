package runs

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type PreparedSteer struct {
	itemID  identity.ItemID
	input   []transcript.ContentBlock
	command SteerCommandBinding
}

type SteerCommandBinding struct {
	CommandIdentity
	SessionID identity.SessionID
	RunID     identity.RunID
	SegmentID identity.SegmentID
}

func (b SteerCommandBinding) Prepare(input []transcript.ContentBlock) (PreparedSteer, error) {
	steer := PreparedSteer{itemID: steerItemID(b.Key), command: b}
	if err := steer.Acceptance().Validate(); err != nil {
		return PreparedSteer{}, err
	}
	if _, err := MaterializeUserMessage(input); err != nil {
		return PreparedSteer{}, err
	}
	steer.input = transcript.CloneContent(input)
	return steer, nil
}

func (p PreparedSteer) ItemID() identity.ItemID { return p.itemID }

func (p PreparedSteer) Input() []transcript.ContentBlock { return transcript.CloneContent(p.input) }

func (p PreparedSteer) Command() SteerCommandBinding { return p.command }

func (p PreparedSteer) Acceptance() CommandAcceptance {
	b := p.command
	return CommandAcceptance{
		Key: b.Key, Fingerprint: b.Fingerprint, RequestID: b.RequestID, Operation: CommandSteerInput,
		SessionID: b.SessionID, RunID: b.RunID, SegmentID: b.SegmentID, UserItemID: p.itemID,
	}
}

func (p PreparedSteer) Equal(other PreparedSteer) bool {
	if p.itemID != other.itemID || !slices.EqualFunc(p.input, other.input, transcript.ContentBlock.Equal) {
		return false
	}
	return p.command == other.command
}

func (c *Coordinator) Steer(ctx context.Context, cmd SteerCommand) (identity.ItemID, error) {
	if err := cmd.Identity.Validate(); err != nil {
		return identity.ItemID{}, err
	}
	executor, err := c.segments.steerTarget(ctx, cmd.RunID, cmd.ExpectedSegmentID)
	if err != nil {
		return identity.ItemID{}, err
	}
	binding := SteerCommandBinding{
		CommandIdentity: cmd.Identity, SessionID: executor.SessionID, RunID: cmd.RunID, SegmentID: cmd.ExpectedSegmentID,
	}
	prepared, err := binding.Prepare(cmd.Input)
	if err != nil {
		return identity.ItemID{}, err
	}
	itemID, err := c.steering.SubmitSteer(ctx, executor, prepared)
	if err != nil {
		if errors.Is(err, ErrExecutorNotLive) {
			return identity.ItemID{}, fmt.Errorf("%w: %w", ErrFinished, err)
		}
		return identity.ItemID{}, err
	}
	c.segments.publications.publishView(executor.SessionID)
	return itemID, nil
}

func (s *Segments) steerTarget(ctx context.Context, runID identity.RunID, segmentID identity.SegmentID) (ExecutorRef, error) {
	// Keep the addressed owner even if the pump retires it during the read.
	// The Run may have parked or ended while activation was in progress.
	owner := s.registry.owner(runID)
	addressed := owner != nil && owner.routes.root.segmentID == segmentID
	var executor *ExecutorRef
	if addressed {
		var err error
		executor, err = owner.activation.wait(ctx)
		if err != nil {
			return ExecutorRef{}, err
		}
	}
	current, found, err := s.runs.Run(ctx, runID)
	if err != nil {
		return ExecutorRef{}, fmt.Errorf("runs: read run %q: %w", runID, err)
	}
	if !found {
		return ExecutorRef{}, ErrNotFound
	}
	if err := RequireRunningSegment(current, segmentID); err != nil {
		return ExecutorRef{}, err
	}
	if !addressed {
		return ExecutorRef{}, fmt.Errorf("%w: %q", ErrSegmentRecovering, segmentID)
	}
	if executor == nil || s.ControlState(current).Stopping {
		return ExecutorRef{}, ErrStopping
	}
	return *executor, nil
}

// Live addressing and the durable recording of a steer both ask the Run the
// same question, so they share one answer.
func RequireRunningSegment(current run.Run, segmentID identity.SegmentID) error {
	if current.Lineage().IsChild() {
		return fmt.Errorf("%w: %q", transcript.ErrNotRoot, current.ID())
	}
	switch status := current.State(); status {
	case run.Waiting:
		return fmt.Errorf("%w: %q", ErrWaiting, current.ID())
	case run.Finished:
		return fmt.Errorf("%w: %q", ErrFinished, current.ID())
	case run.Running:
	default:
		return fmt.Errorf("runs: run %q has unknown status %q", current.ID(), status)
	}
	if current.Compaction() != nil {
		return fmt.Errorf("%w: run %q compacts it", run.ErrSessionBusy, current.ID())
	}
	if current.ActiveSegmentID() != segmentID {
		return fmt.Errorf("%w: run %q is executing %q", ErrStaleSegment, current.ID(), current.ActiveSegmentID())
	}
	return nil
}

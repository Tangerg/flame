package runs

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
)

// A steer keeps the original input for the receipt and its model projection
// for Scope. Both views are borrowed until SubmitSteer returns.
type PreparedSteer struct {
	acceptance CommandAcceptance
	input      []transcript.ContentBlock
	message    chat.Message
}

func (p PreparedSteer) Acceptance() CommandAcceptance        { return p.acceptance }
func (p PreparedSteer) InputView() []transcript.ContentBlock { return p.input }
func (p PreparedSteer) Message() chat.Message                { return p.message }

func (c *Coordinator) Steer(ctx context.Context, cmd SteerCommand) error {
	executor, err := c.segments.steerTarget(ctx, cmd.RunID, cmd.ExpectedSegmentID)
	if err != nil {
		return err
	}
	acceptance := CommandAcceptance{
		Key: cmd.Identity.Key, Fingerprint: cmd.Identity.Fingerprint, RequestID: cmd.Identity.RequestID,
		Operation: CommandSteerInput, SessionID: executor.SessionID, RunID: cmd.RunID,
		SegmentID: cmd.ExpectedSegmentID, UserItemID: steerItemID(cmd.Identity.Key),
	}
	if err := acceptance.Validate(); err != nil {
		return err
	}
	prompt, err := prepareUserPrompt(cmd.Input)
	if err != nil {
		return err
	}
	input := PreparedSteer{acceptance: acceptance, input: cmd.Input, message: prompt.Message}
	if err := c.steering.SubmitSteer(ctx, executor, input); err != nil {
		if errors.Is(err, ErrExecutorNotLive) {
			return fmt.Errorf("%w: %w", ErrFinished, err)
		}
		return err
	}
	c.segments.publications.publishView(executor.SessionID)
	return nil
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

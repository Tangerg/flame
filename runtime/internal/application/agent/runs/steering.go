package runs

import (
	"context"
	"errors"
	"fmt"
	"slices"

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
	itemID := derivedItemID(CommandSteerInput.KeyDigest(b.Key))
	if err := b.acceptance(itemID, input).Validate(); err != nil {
		return PreparedSteer{}, err
	}
	return PreparedSteer{itemID: itemID, input: transcript.CloneContent(input), command: b}, nil
}

func (p PreparedSteer) ItemID() identity.ItemID { return p.itemID }

func (p PreparedSteer) Input() []transcript.ContentBlock { return transcript.CloneContent(p.input) }

func (p PreparedSteer) Command() SteerCommandBinding { return p.command }

func (p PreparedSteer) Acceptance() CommandAcceptance {
	return p.command.acceptance(p.itemID, p.Input())
}

func (b SteerCommandBinding) acceptance(itemID identity.ItemID, input []transcript.ContentBlock) CommandAcceptance {
	return CommandAcceptance{
		Key: b.Key, Fingerprint: b.Fingerprint, RequestID: b.RequestID, Operation: CommandSteerInput,
		SessionID: b.SessionID, RunID: b.RunID, SegmentID: b.SegmentID, UserItemID: itemID, SteerInput: input,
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
	live, _, err := c.segments.addressLiveSegment(ctx, cmd.RunID, cmd.ExpectedSegmentID)
	if err != nil {
		return identity.ItemID{}, err
	}
	if err := live.owner.awaitActivation(ctx); err != nil {
		return identity.ItemID{}, err
	}
	live, durable, err := c.segments.addressLiveSegment(ctx, cmd.RunID, cmd.ExpectedSegmentID)
	if err != nil {
		return identity.ItemID{}, err
	}
	rec := live.record
	if c.segments.ControlState(durable).Stopping {
		return identity.ItemID{}, ErrRunStopping
	}
	binding := SteerCommandBinding{
		CommandIdentity: cmd.Identity, SessionID: durable.SessionID(), RunID: durable.ID(), SegmentID: cmd.ExpectedSegmentID,
	}
	prepared, err := binding.Prepare(cmd.Input)
	if err != nil {
		return identity.ItemID{}, err
	}
	itemID, err := c.steering.SubmitSteer(ctx, ExecutorRef{SessionID: durable.SessionID(), ExecutorID: rec.ExecutorID}, prepared)
	if err != nil {
		if errors.Is(err, ErrExecutorNotLive) {
			return identity.ItemID{}, fmt.Errorf("%w: %w", ErrRunFinished, err)
		}
		return identity.ItemID{}, err
	}
	c.segments.publications.publishView(durable.SessionID())
	return itemID, nil
}

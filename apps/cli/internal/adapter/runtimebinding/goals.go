package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Connection) GetGoal(ctx context.Context, key protocol.SessionKey) (protocol.GoalSlot, error) {
	slot, err := c.client.GetGoal(ctx, key)
	if err != nil {
		return protocol.GoalSlot{}, classifyError(err)
	}
	if slot.Current != nil && slot.Current.SessionKey != key {
		return protocol.GoalSlot{}, runtimeContractViolation("unexpected goal session for %q", key.SessionID)
	}
	return *slot, nil
}

func (c *Connection) ClearGoal(ctx context.Context, target protocol.GoalTarget) error {
	_, err := c.change(ctx, "goals.clear", target.GoalID, target, c.client.ClearGoal)
	return err
}

func (c *Connection) StartGoal(ctx context.Context, in protocol.StartGoalRequest) error {
	const method = "goals.start"
	// A goal does not start over because nobody saw it start.
	action := in
	action.SlotVersion = ""
	if in.Replace != nil {
		action.Replace = new(*in.Replace)
		action.Replace.Version = ""
	}
	_, err := c.carryOut(ctx, journal.Write{Method: method, Action: action}, c.command(method, in, c.client.StartGoal))
	return err
}

func (c *Connection) ReviseGoal(ctx context.Context, in protocol.ReviseGoalRequest) error {
	_, err := c.change(ctx, "goals.revise", in.GoalID, in, c.client.ReviseGoal)
	return err
}

func (c *Connection) StopGoal(ctx context.Context, in protocol.GoalTarget) error {
	_, err := c.change(ctx, "goals.stop", in.GoalID, in, c.client.StopGoal)
	return err
}

func (c *Connection) ResumeGoal(ctx context.Context, in protocol.GoalTarget) error {
	_, err := c.change(ctx, "goals.resume", in.GoalID, in, c.client.ResumeGoal)
	return err
}

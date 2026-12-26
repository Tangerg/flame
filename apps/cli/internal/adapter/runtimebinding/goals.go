package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) GetGoal(ctx context.Context, key protocol.SessionKey) (protocol.GoalSlot, error) {
	slot, err := r.client.GetGoal(ctx, key)
	if err != nil {
		return protocol.GoalSlot{}, classifyError(err)
	}
	if slot.Current != nil && slot.Current.SessionKey != key {
		return protocol.GoalSlot{}, runtimeContractViolation("unexpected goal session for %q", key.SessionID)
	}
	return *slot, nil
}

func (r *Connection) ClearGoal(ctx context.Context, target protocol.GoalTarget) error {
	_, err := r.change(ctx, "goals.clear", target.GoalID, target, r.client.ClearGoal)
	return err
}

func (r *Connection) StartGoal(ctx context.Context, in protocol.StartGoalRequest) error {
	const method = "goals.start"
	// A goal does not start over because nobody saw it start.
	action := in
	action.SlotVersion = ""
	if in.Replace != nil {
		action.Replace = new(*in.Replace)
		action.Replace.Version = ""
	}
	_, err := r.carryOut(ctx, journal.Write{Method: method, Action: action}, r.command(method, in, r.client.StartGoal))
	return err
}

func (r *Connection) ReviseGoal(ctx context.Context, in protocol.ReviseGoalRequest) error {
	_, err := r.change(ctx, "goals.revise", in.GoalID, in, r.client.ReviseGoal)
	return err
}

func (r *Connection) StopGoal(ctx context.Context, in protocol.GoalTarget) error {
	_, err := r.change(ctx, "goals.stop", in.GoalID, in, r.client.StopGoal)
	return err
}

func (r *Connection) ResumeGoal(ctx context.Context, in protocol.GoalTarget) error {
	_, err := r.change(ctx, "goals.resume", in.GoalID, in, r.client.ResumeGoal)
	return err
}

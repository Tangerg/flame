package runtimebinding

import (
	"context"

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
	_, err := r.client.ClearGoal(ctx, target, r.commandOptions())
	return classifyError(err)
}

func (r *Connection) StartGoal(ctx context.Context, in protocol.StartGoalRequest) error {
	_, err := r.client.StartGoal(ctx, in, r.commandOptions())
	return classifyError(err)
}

func (r *Connection) ReviseGoal(ctx context.Context, in protocol.ReviseGoalRequest) error {
	_, err := r.client.ReviseGoal(ctx, in, r.commandOptions())
	return classifyError(err)
}

func (r *Connection) StopGoal(ctx context.Context, in protocol.GoalTarget) error {
	_, err := r.client.StopGoal(ctx, in, r.commandOptions())
	return classifyError(err)
}

func (r *Connection) ResumeGoal(ctx context.Context, in protocol.GoalTarget) error {
	_, err := r.client.ResumeGoal(ctx, in, r.commandOptions())
	return classifyError(err)
}

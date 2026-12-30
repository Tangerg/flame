package runs

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

func (c *Cancellations) loadWaitingCancellationItems(ctx context.Context, plan *waitingCancellationPlan) error {
	itemsByID, err := plan.pending.readItems(ctx, c.items)
	if err != nil {
		return err
	}
	spawningItemID := plan.target.Lineage().SpawnedByItemID()
	spawningItem, found := itemsByID[spawningItemID]
	if !found {
		return fmt.Errorf("runs: waiting child run %q spawning item %q is missing from pending", plan.target.ID(), spawningItemID)
	}
	if err := validateWaitingCancellationSpawningItem(*plan, spawningItem); err != nil {
		return err
	}
	parked, err := plan.pending.matchItems(plan.target.SessionID(), itemsByID)
	if err != nil {
		return fmt.Errorf("runs: waiting cancellation: %w", err)
	}
	plan.items = itemsByID
	survives := func(item transcript.Item) bool {
		_, ok := plan.survivingRuns[item.RunID()]
		return ok
	}
	plan.canceled = unsettledItems{
		requests: slices.DeleteFunc(parked.requests, survives),
		tools:    slices.DeleteFunc(parked.tools, survives),
	}
	return nil
}

func validateWaitingCancellationSpawningItem(plan waitingCancellationPlan, item transcript.Item) error {
	if err := item.ValidateSpawns(plan.root.SessionID(), plan.target.Lineage().ParentRunID()); err != nil {
		return fmt.Errorf("runs: waiting child run %q: %w", plan.target.ID(), err)
	}
	switch {
	case item.ID() != plan.target.Lineage().SpawnedByItemID():
		return fmt.Errorf(
			"runs: waiting child run %q resolved spawning item %q, want %q",
			plan.target.ID(),
			item.ID(),
			plan.target.Lineage().SpawnedByItemID(),
		)
	case item.Status() != transcript.ItemRunning:
		return fmt.Errorf("runs: spawning item %q is in status %s, want running", item.ID(), item.Status())
	}
	call, present := item.ToolCall()
	if !present {
		return fmt.Errorf("runs: spawning item %q has no tool invocation", item.ID())
	}
	if call.Failure != nil {
		return fmt.Errorf("runs: spawning item %q already carries a failure", item.ID())
	}
	return nil
}

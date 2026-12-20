package runs

import (
	"context"
	"fmt"
	"slices"

	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// The Session claim holds this partition fixed from executor preparation through the durable commit.
type waitingCancellationTree struct {
	root, target           rundomain.Run
	parkedRuns             []rundomain.Run
	pending                Pending
	targetSubtree          []rundomain.Run
	canceledMembers        map[string]identity.RunID
	survivingRuns          map[identity.RunID]rundomain.Run
	survivingContinuations []Continuation
	survivingInterrupts    []OpenInterrupt
}

func (t waitingCancellationTree) staysWaiting() bool { return len(t.survivingInterrupts) > 0 }

type waitingCancellationPlan struct {
	waitingCancellationTree
	items         map[identity.ItemID]transcript.Item
	canceledTools []transcript.Item
	withdrawn     []transcript.Item
}

func (c *Cancellations) planWaitingChildCancellation(ctx context.Context, runID identity.RunID) (waitingCancellationPlan, error) {
	values, err := c.runs.Tree(ctx, runID)
	if err != nil {
		return waitingCancellationPlan{}, err
	}
	target, found := runByID(values, runID)
	switch {
	case !found:
		return waitingCancellationPlan{}, fmt.Errorf("%w: %q", ErrRunNotFound, runID)
	case target.State().IsTerminal():
		return waitingCancellationPlan{}, fmt.Errorf("%w: %q", ErrRunFinished, runID)
	case target.State() != rundomain.Waiting:
		return waitingCancellationPlan{}, fmt.Errorf("%w: Run %q is %s", rundomain.ErrSessionBusy, runID, target.State())
	}
	rootID := target.Lineage().RootRunID()
	if live, found := c.segments.registry.Get(rootID); found {
		if err := live.owner.wait(ctx); err != nil {
			return waitingCancellationPlan{}, err
		}
	}
	pending, found, err := c.interrupts.Get(ctx, rootID)
	if err != nil {
		return waitingCancellationPlan{}, err
	}
	if !found {
		return waitingCancellationPlan{}, fmt.Errorf("runs: waiting root Run %q has no open interrupt", rootID)
	}
	plan, err := partitionWaitingCancellation(target.ID(), values, pending)
	if err != nil {
		return waitingCancellationPlan{}, err
	}
	if err := c.loadWaitingCancellationItems(ctx, &plan); err != nil {
		return waitingCancellationPlan{}, err
	}
	return plan, nil
}

func partitionWaitingCancellation(targetID identity.RunID, values []rundomain.Run, pending Pending) (waitingCancellationPlan, error) {
	pending = pending.Clone()
	topology, active, err := pending.parkedTree(values)
	if err != nil {
		return waitingCancellationPlan{}, fmt.Errorf("runs: waiting root %q: %w", pending.Root().RunID, err)
	}
	subtree, found := topology.SubtreePostorder(targetID)
	if !found || targetID == pending.Root().RunID {
		return waitingCancellationPlan{}, fmt.Errorf("runs: cancellation target %q is not a child of the parked tree", targetID)
	}
	target := active[targetID]
	partition := waitingCancellationTree{
		root: active[pending.Root().RunID], target: target, parkedRuns: slices.Clone(values), pending: pending,
		survivingRuns: active, canceledMembers: make(map[string]identity.RunID, len(subtree)),
	}
	for _, id := range subtree {
		partition.targetSubtree = append(partition.targetSubtree, active[id])
		delete(partition.survivingRuns, id)
	}
	for _, member := range pending.Continuations {
		if _, survives := partition.survivingRuns[member.RunID]; !survives {
			partition.canceledMembers[member.MemberID] = member.RunID
			continue
		}
		// Only the executor can settle the spawning call in the parent's original round order.
		if member.RunID == target.Lineage().ParentRunID() && !slices.ContainsFunc(member.DrainedTools, func(tool DrainedTool) bool {
			return tool.ItemID == target.Lineage().SpawnedByItemID()
		}) {
			return waitingCancellationPlan{}, fmt.Errorf("runs: parent Run %q did not retain spawning Item %q", member.RunID, target.Lineage().SpawnedByItemID())
		}
		partition.survivingContinuations = append(partition.survivingContinuations, member)
	}
	for _, request := range pending.Interrupts {
		if _, canceled := partition.canceledMembers[request.MemberID]; !canceled {
			partition.survivingInterrupts = append(partition.survivingInterrupts, request)
		}
	}
	return waitingCancellationPlan{waitingCancellationTree: partition}, nil
}

func runByID(values []rundomain.Run, runID identity.RunID) (rundomain.Run, bool) {
	for _, value := range values {
		if value.ID() == runID {
			return value, true
		}
	}
	return rundomain.Run{}, false
}

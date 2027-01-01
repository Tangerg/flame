package runs

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	scoperun "github.com/Tangerg/scope/agent/run"
)

// The Session claim holds this partition fixed from executor preparation through the durable commit.
type waitingCancellationTree struct {
	root, target           run.Run
	parkedRuns             []run.Run
	pending                Pending
	targetSubtree          []run.Run
	canceledMembers        map[scoperun.ProcessID]identity.RunID
	survivingRuns          map[identity.RunID]run.Run
	survivingContinuations []Continuation
	survivingInterrupts    []OpenInterrupt
}

func (t waitingCancellationTree) staysWaiting() bool { return len(t.survivingInterrupts) > 0 }

type waitingCancellationPlan struct {
	waitingCancellationTree
	items    map[identity.ItemID]transcript.Item
	canceled unsettledItems
}

func (c *Cancellations) planWaitingChildCancellation(ctx context.Context, runID identity.RunID) (waitingCancellationPlan, error) {
	values, err := c.runs.Tree(ctx, runID)
	if err != nil {
		return waitingCancellationPlan{}, err
	}
	target, found := runByID(values, runID)
	if !found || target.State() != run.Waiting {
		return waitingCancellationPlan{}, errRunMoved
	}
	rootID := target.RootID()
	pending, found, err := c.interrupts.Get(ctx, rootID)
	if err != nil {
		return waitingCancellationPlan{}, err
	}
	if !found {
		return waitingCancellationPlan{}, fmt.Errorf("runs: waiting root run %q has no open interrupt", rootID)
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

func partitionWaitingCancellation(targetID identity.RunID, values []run.Run, pending Pending) (waitingCancellationPlan, error) {
	pending = pending.Clone()
	tree, err := pending.parkedTree(values)
	if err != nil {
		return waitingCancellationPlan{}, fmt.Errorf("runs: waiting root %q: %w", pending.Root().RunID, err)
	}
	subtree, found := tree.topology.SubtreePostorder(targetID)
	if !found || targetID == pending.Root().RunID {
		return waitingCancellationPlan{}, fmt.Errorf("runs: cancellation target %q is not a child of the parked tree", targetID)
	}
	target := tree.runsByID[targetID]
	partition := waitingCancellationTree{
		root: tree.root, target: target, parkedRuns: slices.Clone(values), pending: pending,
		survivingRuns: tree.runsByID, canceledMembers: make(map[scoperun.ProcessID]identity.RunID, len(subtree)),
	}
	for _, id := range subtree {
		partition.targetSubtree = append(partition.targetSubtree, partition.survivingRuns[id])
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
			return waitingCancellationPlan{}, fmt.Errorf("runs: parent run %q did not retain spawning item %q", member.RunID, target.Lineage().SpawnedByItemID())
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

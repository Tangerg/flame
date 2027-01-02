package runs

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func validatePendingRunTree(pending Pending, values []run.Run) error {
	if _, err := pending.parkedTree(values); err != nil {
		return fmt.Errorf("validate parked run tree %q: %w", pending.Root().RunID, err)
	}
	return nil
}

func (p Pending) parkedTree(values []run.Run) (activeTree, error) {
	tree, err := newActiveTree(p.Root().RunID, values)
	if err != nil {
		return activeTree{}, err
	}
	return tree, p.validateTree(tree)
}

func (p Pending) validateTree(tree activeTree) error {
	if tree.root.State() != run.Waiting {
		return fmt.Errorf("root run is %s", tree.root.State())
	}
	if err := p.validateOrder(tree.topology); err != nil {
		return err
	}
	return p.checkCapabilities(tree.root)
}

func (p Pending) checkCapabilities(root run.Run) error {
	capabilities := root.Capabilities()
	for _, open := range p.record.Interrupts {
		if !slices.Contains(capabilities.InterruptTypes, open.Type()) {
			return fmt.Errorf("interrupt item %q has type %q outside the root run's capabilities", open.ItemID, open.Type())
		}
	}
	if len(p.record.Continuations) > 1 && !capabilities.ChildRuns {
		return errors.New("child runs park under a root without child-run capability")
	}
	return nil
}

func (p Pending) validateOrder(tree run.Tree) error {
	order := tree.Postorder()
	if len(order) != len(p.record.Continuations) {
		return fmt.Errorf("%d continuations do not cover %d runs", len(p.record.Continuations), len(order))
	}
	for index, runID := range order {
		if p.record.Continuations[index].RunID != runID {
			return fmt.Errorf("continuation[%d] is run %q, canonical postorder requires %q", index, p.record.Continuations[index].RunID, runID)
		}
	}
	return nil
}

// The target has a terminal decision in Runtime, but Scope may still
// need that part of the original tree to finish the cancellation.
func (p Pending) beforeCancellation(values []run.Run) (map[identity.RunID]run.Run, error) {
	byID := make(map[identity.RunID]run.Run, len(values))
	for _, value := range values {
		byID[value.ID()] = value
	}
	root := byID[p.Root().RunID]
	members := make([]run.TreeMember, len(p.record.Continuations))
	for index, member := range p.record.Continuations {
		value, found := byID[member.RunID]
		if !found || value.SessionID() != root.SessionID() {
			return nil, fmt.Errorf("runs: original cancellation member %q missing", member.RunID)
		}
		members[index] = value.TreeMember()
	}
	tree, err := run.NewTree(root.ID(), members)
	if err != nil {
		return nil, err
	}
	if err := p.validateOrder(tree); err != nil {
		return nil, err
	}
	return byID, p.checkCapabilities(root)
}

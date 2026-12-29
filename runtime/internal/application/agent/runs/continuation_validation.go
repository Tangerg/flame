package runs

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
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
	if err := p.Validate(); err != nil {
		return err
	}
	if tree.root.State() != run.Waiting {
		return fmt.Errorf("root run is %s", tree.root.State())
	}
	if len(tree.runsByID) != len(p.Continuations) {
		return fmt.Errorf("%d continuations do not cover %d active runs", len(p.Continuations), len(tree.runsByID))
	}
	for index, runID := range tree.topology.Postorder() {
		if p.Continuations[index].RunID != runID {
			return fmt.Errorf("continuation[%d] is run %q, canonical postorder requires %q", index, p.Continuations[index].RunID, runID)
		}
	}
	capabilities := tree.root.Capabilities()
	for _, open := range p.Interrupts {
		if !slices.Contains(capabilities.InterruptTypes, open.Type()) {
			return fmt.Errorf("interrupt item %q has type %q outside the root run's capabilities", open.ItemID, open.Type())
		}
	}
	if len(p.Continuations) > 1 && !capabilities.ChildRuns {
		return errors.New("child runs park under a root without child-run capability")
	}
	return nil
}

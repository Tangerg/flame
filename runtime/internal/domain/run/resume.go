package run

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"
)

type TreeResumeDraft struct {
	Runs []Replacement
}

func (t TreeResumeDraft) Root() Run {
	if len(t.Runs) == 0 {
		return Run{}
	}
	return t.Runs[len(t.Runs)-1].State()
}

func (t TreeResumeDraft) ValidateForTree(expectedSessionID identity.SessionID, expectedRootRunID identity.RunID) error {
	if err := t.Validate(); err != nil {
		return err
	}
	root := t.Root()
	if root.SessionID() != expectedSessionID {
		return fmt.Errorf("run: tree resume session %q does not match requested identity %q", root.SessionID(), expectedSessionID)
	}
	if root.ID() != expectedRootRunID {
		return fmt.Errorf("run: tree resume root %q does not match requested identity %q", root.ID(), expectedRootRunID)
	}
	return nil
}

func (t TreeResumeDraft) Validate() error {
	if len(t.Runs) == 0 {
		return errors.New("run: tree resume has no runs")
	}
	root := t.Root()
	if !root.Lineage().IsRoot() {
		return fmt.Errorf("run: tree resume final run %q is not a root", root.ID())
	}
	seen := make(map[identity.RunID]struct{}, len(t.Runs))
	for index, replacement := range t.Runs {
		if err := replacement.Validate(); err != nil {
			return fmt.Errorf("run: tree resume run[%d]: %w", index, err)
		}
		resumed := replacement.State()
		if replacement.Expected().State() != Waiting || resumed.State() != Running {
			return fmt.Errorf("run: tree resume run %q does not move from waiting to running", resumed.ID())
		}
		if resumed.SessionID() != root.SessionID() || resumed.RootID() != root.ID() {
			return fmt.Errorf("run: tree resume run %q is outside root %q", resumed.ID(), root.ID())
		}
		if !resumed.UpdatedAt().Equal(root.UpdatedAt()) {
			return fmt.Errorf("run: tree resume run %q reopens at another time than its root", resumed.ID())
		}
		if _, duplicate := seen[resumed.ID()]; duplicate {
			return fmt.Errorf("run: tree resume repeats run %q", resumed.ID())
		}
		seen[resumed.ID()] = struct{}{}
	}
	return nil
}

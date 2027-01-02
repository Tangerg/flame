package run

import (
	"errors"
	"fmt"
	"iter"
	"slices"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"
)

// TreeResume holds the replacements in the validated continuation's postorder.
type TreeResume struct {
	members []Replacement
}

type ResumeMember struct {
	Parked    Run
	SegmentID identity.SegmentID
}

func ResumeTree(members []ResumeMember, at time.Time) (TreeResume, error) {
	if len(members) == 0 {
		return TreeResume{}, errors.New("run: tree resume has no runs")
	}
	root := members[len(members)-1].Parked
	if !root.Lineage().IsRoot() {
		return TreeResume{}, fmt.Errorf("run: tree resume final run %q is not a root", root.ID())
	}
	seen := make(map[identity.RunID]struct{}, len(members))
	changes := make([]Replacement, len(members))
	for index, member := range members {
		parked := member.Parked
		if parked.SessionID() != root.SessionID() || parked.RootID() != root.ID() {
			return TreeResume{}, fmt.Errorf("run: tree resume run %q is outside root %q", parked.ID(), root.ID())
		}
		if _, duplicate := seen[parked.ID()]; duplicate {
			return TreeResume{}, fmt.Errorf("run: tree resume repeats run %q", parked.ID())
		}
		seen[parked.ID()] = struct{}{}
		opened, err := parked.resume(member.SegmentID, at)
		if err != nil {
			return TreeResume{}, fmt.Errorf("resume run %q: %w", parked.ID(), err)
		}
		changes[index] = Replacement{expected: parked, state: opened}
	}
	return TreeResume{members: changes}, nil
}

func (t TreeResume) Replacements() iter.Seq2[int, Replacement] { return slices.All(t.members) }

func (t TreeResume) Len() int { return len(t.members) }

func (t TreeResume) Root() Run { return t.members[len(t.members)-1].State() }

func (t TreeResume) CheckRoot(sessionID identity.SessionID, runID identity.RunID) error {
	root := t.Root()
	if root.SessionID() != sessionID {
		return fmt.Errorf("run: tree resume session %q does not match requested identity %q", root.SessionID(), sessionID)
	}
	if root.ID() != runID {
		return fmt.Errorf("run: tree resume root %q does not match requested identity %q", root.ID(), runID)
	}
	return nil
}

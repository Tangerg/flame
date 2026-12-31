package runs

import (
	"fmt"
	"iter"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// Finished siblings stay in history, but only live members participate in a
// continuation or terminate together. The root is always the last to settle.
type activeTree struct {
	root     run.Run
	topology run.Tree
	runsByID map[identity.RunID]run.Run
}

func newActiveTree(rootID identity.RunID, values []run.Run) (activeTree, error) {
	members := make([]run.TreeMember, 0, len(values))
	active := make(map[identity.RunID]run.Run)
	for _, value := range values {
		if value.State().IsTerminal() {
			continue
		}
		members = append(members, value.TreeMember())
		active[value.ID()] = value
	}
	topology, err := run.NewTree(rootID, members)
	if err != nil {
		return activeTree{}, err
	}
	root := active[rootID]
	for _, member := range members {
		value := active[member.RunID]
		if value.SessionID() != root.SessionID() || value.State() != root.State() {
			return activeTree{}, fmt.Errorf("run %q does not share root %q's session and state", value.ID(), rootID)
		}
	}
	return activeTree{root: root, topology: topology, runsByID: active}, nil
}

func (t activeTree) orderedRuns() []run.Run {
	values := make([]run.Run, 0, len(t.runsByID))
	for _, id := range t.topology.Postorder() {
		values = append(values, t.runsByID[id])
	}
	return values
}

// A transition follows the prior commits in this tree even when the wall
// clock moved back during a pause. Other trees have independent histories.
func treeTime(members iter.Seq[run.Run]) time.Time {
	now := time.Now()
	for member := range members {
		if at := member.UpdatedAt(); at.After(now) {
			now = at
		}
	}
	return now.UTC()
}

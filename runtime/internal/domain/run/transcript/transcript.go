package transcript

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

var (
	ErrRunNotFound = errors.New("run not found in timeline")
	ErrNotRoot     = errors.New("run is not a root run")
)

type Position string

const (
	Beginning Position = "beginning"
	Before    Position = "before"
	Through   Position = "through"
	Latest    Position = "latest"
)

type tree struct {
	root     identity.RunID
	mark     run.MessageMark
	children []identity.RunID
}

// A history change always keeps or discards a whole tree.
type Trees []tree

func (t Trees) RootIDs() []identity.RunID {
	ids := make([]identity.RunID, len(t))
	for i, node := range t {
		ids[i] = node.root
	}
	return ids
}

func (t Trees) RunIDs() []identity.RunID {
	ids := make([]identity.RunID, 0, len(t))
	for _, node := range t {
		ids = append(ids, node.root)
		ids = append(ids, node.children...)
	}
	return ids
}

func (t Trees) LastRoot() identity.RunID {
	if len(t) == 0 {
		return identity.RunID{}
	}
	return t[len(t)-1].root
}

func (t Trees) MessageCount() (int, error) {
	if len(t) == 0 {
		return 0, nil
	}
	last := t[len(t)-1]
	count, known := last.mark.Count()
	if !known || count < 0 {
		return 0, fmt.Errorf("%w: root %q has no valid message boundary", ErrRunNotFound, last.root)
	}
	return count, nil
}

type Boundary struct {
	Kept, Dropped Trees
}

// Runs arrive in creation order with ID breaking ties. Attach children by
// lineage because a child can tie with a different tree's root.
func Split(runs []run.Run, position Position, id identity.RunID) (Boundary, error) {
	var roots Trees
	children := make(map[identity.RunID][]identity.RunID)
	target := -1
	for _, current := range runs {
		if !current.State().IsTerminal() {
			return Boundary{}, run.ErrSessionBusy
		}
		if !current.Lineage().IsRoot() {
			if current.ID() == id {
				return Boundary{}, fmt.Errorf("%w: %q", ErrNotRoot, id)
			}
			root := current.Lineage().RootRunID()
			children[root] = append(children[root], current.ID())
			continue
		}
		if current.ID() == id {
			target = len(roots)
		}
		roots = append(roots, tree{root: current.ID(), mark: current.MessageMark()})
	}
	for i := range roots {
		root := &roots[i]
		root.children = children[root.root]
		delete(children, root.root)
	}
	if len(children) != 0 {
		return Boundary{}, errors.New("timeline contains a child without its root")
	}
	var cut int
	switch {
	case position == Latest:
		cut = len(roots)
	case position == Beginning || position == Through && id.IsZero():
		cut = 0
	case target < 0:
		return Boundary{}, ErrRunNotFound
	case position == Before:
		cut = target
	case position == Through:
		cut = target + 1
	default:
		return Boundary{}, fmt.Errorf("unknown timeline position %q", position)
	}
	return Boundary{Kept: roots[:cut:cut], Dropped: roots[cut:]}, nil
}

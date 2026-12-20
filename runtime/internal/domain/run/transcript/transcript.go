package transcript

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

var (
	ErrRunNotFound = errors.New("run not found in timeline")
	ErrNotRoot     = errors.New("run is not a root run")
)

type RunNode struct {
	ID          identity.RunID
	Lineage     run.Lineage
	CreatedAt   time.Time
	MessageMark run.MessageMark
	Terminal    bool
}

func (r RunNode) IsRoot() bool { return r.Lineage.IsRoot() }

type Timeline []RunNode

func TimelineFromRuns(runs []run.Run) Timeline {
	nodes := make(Timeline, len(runs))
	for i, current := range runs {
		nodes[i] = RunNode{
			ID: current.ID(), Lineage: current.Lineage(),
			CreatedAt: current.CreatedAt(), MessageMark: current.MessageMark(),
			Terminal: current.State().IsTerminal(),
		}
	}
	return nodes
}

type Boundary struct {
	KeepMessageMark run.MessageMark
	KeepRunID       identity.RunID
	Dropped         []RunNode
}

func (b Boundary) DroppedRunIDs() []identity.RunID {
	ids := make([]identity.RunID, len(b.Dropped))
	for i, node := range b.Dropped {
		ids[i] = node.ID
	}
	return ids
}

func (t Timeline) BoundaryAt(runID identity.RunID) (Boundary, error) {
	nodes, err := t.ordered()
	if err != nil {
		return Boundary{}, err
	}
	if index := slices.IndexFunc(nodes, func(n RunNode) bool { return n.ID == runID }); index >= 0 && !nodes[index].IsRoot() {
		return Boundary{}, fmt.Errorf("%w: %q", ErrNotRoot, runID)
	}
	return boundaryAtOrdered(nodes, runID)
}

// ResolveRoot reduces a movable or exclusive selection to a concrete
// inclusive boundary. The zero ID always means the empty prefix after review.
func (t Timeline) ResolveRoot(id identity.RunID, before, latest bool) (identity.RunID, error) {
	nodes, err := t.ordered()
	if err != nil {
		return identity.RunID{}, err
	}
	var last identity.RunID
	for _, node := range nodes {
		if !node.IsRoot() {
			continue
		}
		if node.ID == id {
			if before {
				return last, nil
			}
			return id, nil
		}
		last = node.ID
	}
	if latest {
		return last, nil
	}
	if id.IsZero() {
		return id, nil
	}
	return identity.RunID{}, ErrRunNotFound
}

// Ordering by time alone would let a child whose clock ties another root's land in
// the wrong tree; identity breaks ties.
func (t Timeline) ordered() ([]RunNode, error) {
	byTime := func(a, b RunNode) int { return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), a.ID.Compare(b.ID)) }
	var roots []RunNode
	children := make(map[identity.RunID][]RunNode)
	for index, node := range t {
		if err := node.Lineage.Validate(node.ID); err != nil {
			return nil, fmt.Errorf("timeline Run[%d]: %w", index, err)
		}
		if node.IsRoot() {
			roots = append(roots, node)
		} else {
			children[node.Lineage.RootRunID()] = append(children[node.Lineage.RootRunID()], node)
		}
	}
	slices.SortFunc(roots, byTime)
	nodes := make([]RunNode, 0, len(t))
	for _, root := range roots {
		tree := children[root.ID]
		slices.SortFunc(tree, byTime)
		nodes = append(append(nodes, root), tree...)
		delete(children, root.ID)
	}
	if len(children) > 0 {
		orphan := children[slices.MinFunc(slices.Collect(maps.Keys(children)), identity.RunID.Compare)][0]
		return nil, fmt.Errorf("timeline child Run %q has no root %q", orphan.ID, orphan.Lineage.RootRunID())
	}
	return nodes, nil
}

func boundaryAtOrdered(nodes []RunNode, runID identity.RunID) (Boundary, error) {
	if runID.IsZero() {
		return Boundary{KeepMessageMark: run.MessageMarkAt(0), Dropped: nodes}, nil
	}
	if err := runID.Validate(); err != nil {
		return Boundary{}, fmt.Errorf("timeline boundary: %w", err)
	}
	idx := slices.IndexFunc(nodes, func(n RunNode) bool { return n.ID == runID })
	if idx < 0 {
		return Boundary{}, ErrRunNotFound
	}
	for k := idx + 1; k < len(nodes); k++ {
		if nodes[k].IsRoot() {
			kept := keptTreeRoot(nodes[:k])
			return Boundary{
				KeepMessageMark: kept.MessageMark,
				KeepRunID:       kept.ID,
				Dropped:         slices.Clone(nodes[k:]),
			}, nil
		}
	}
	kept := keptTreeRoot(nodes)
	return Boundary{KeepMessageMark: kept.MessageMark, KeepRunID: kept.ID}, nil
}

func keptTreeRoot(nodes []RunNode) RunNode {
	for index := len(nodes) - 1; index >= 0; index-- {
		if nodes[index].IsRoot() {
			return nodes[index]
		}
	}
	return nodes[len(nodes)-1]
}

func (t Timeline) KeptRuns(id identity.RunID) ([]identity.RunID, error) {
	nodes, err := t.ordered()
	if err != nil {
		return nil, err
	}
	boundary, err := boundaryAtOrdered(nodes, id)
	if err != nil {
		return nil, err
	}
	kept := nodes[:len(nodes)-len(boundary.Dropped)]
	ids := make([]identity.RunID, 0, len(kept))
	for _, node := range kept {
		ids = append(ids, node.ID)
	}
	return ids, nil
}

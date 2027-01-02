package runs

import (
	"fmt"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	scoperun "github.com/Tangerg/scope/agent/run"
)

type executorRoute struct {
	memberID  scoperun.ProcessID
	runID     identity.RunID
	segmentID identity.SegmentID
	lineage   run.Lineage
	reducer   *reducer
	boundary  *run.Run
	settled   chan struct{}
}

func (e *executorRoute) parked() bool {
	return e.boundary != nil && e.boundary.State() == run.Waiting
}

func (e *executorRoute) settle(boundary *run.Run) {
	e.boundary = boundary
	close(e.settled)
}

// The pump is the only writer. Cancellation needs a stable address while a
// child start or a pause becomes visible, never a lock on ordinary calls.
type executorRoutes struct {
	mu       sync.Mutex
	root     *executorRoute
	byMember map[scoperun.ProcessID]*executorRoute
	byRunID  map[identity.RunID]*executorRoute
}

func (spec segmentScope) newRoute(memberID scoperun.ProcessID, opened run.Run) *executorRoute {
	return &executorRoute{
		memberID:  memberID,
		runID:     opened.ID(),
		segmentID: opened.ActiveSegmentID(),
		lineage:   opened.Lineage(),
		settled:   make(chan struct{}),
		reducer: newReducer(reducerConfig{
			Opened: opened, Workspace: spec.Workspace, Isolated: spec.Isolated,
		}),
	}
}

func newExecutorRoutes(size int) *executorRoutes {
	return &executorRoutes{
		byMember: make(map[scoperun.ProcessID]*executorRoute, size),
		byRunID:  make(map[identity.RunID]*executorRoute, size),
	}
}

func (e *executorRoutes) add(route *executorRoute) {
	if route.lineage.IsRoot() {
		e.root = route
	}
	e.byMember[route.memberID] = route
	e.byRunID[route.runID] = route
}

func (e *executorRoutes) cancellationTarget(id identity.RunID) *executorRoute {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.byRunID[id]
}

func (e *executorRoutes) unfinishedInPostorder() ([]*executorRoute, error) {
	members := make([]run.TreeMember, 0, len(e.byRunID))
	for id, route := range e.byRunID {
		if route.boundary == nil {
			members = append(members, run.TreeMember{RunID: id, Lineage: route.lineage})
		}
	}
	if len(members) == 0 {
		return nil, nil
	}
	tree, err := run.NewTree(e.root.runID, members)
	if err != nil {
		return nil, fmt.Errorf("runs: unfinished executor routes: %w", err)
	}
	ordered := make([]*executorRoute, 0, len(members))
	for _, id := range tree.Postorder() {
		ordered = append(ordered, e.byRunID[id])
	}
	return ordered, nil
}

func (e *executorRoutes) unfinishedCount() int {
	count := 0
	for _, route := range e.byRunID {
		if route.boundary == nil {
			count++
		}
	}
	return count
}

func (e *executorRoutes) resolve(memberID scoperun.ProcessID) (*executorRoute, error) {
	route := e.byMember[memberID]
	if route == nil {
		return nil, fmt.Errorf("runs: executor member %q has no admitted run", memberID)
	}
	if route.boundary != nil {
		return nil, fmt.Errorf("runs: executor member %q published after its segment finished", memberID)
	}
	return route, nil
}

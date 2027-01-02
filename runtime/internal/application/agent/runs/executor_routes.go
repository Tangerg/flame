package runs

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

type executorRoute struct {
	memberID  scoperun.ProcessID
	runID     identity.RunID
	segmentID identity.SegmentID
	lineage   run.Lineage
	reducer   *reducer
	resumed   *run.Replacement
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

func (s *Segments) openingRoutes(ctx context.Context, spec segmentSpec) (*executorRoutes, error) {
	switch opening := spec.Opening.(type) {
	case rootOpening:
		return spec.rootExecutorRoutes(opening)
	case treeResumption:
		return s.resumedExecutorRoutes(ctx, spec, opening.Continuation)
	default:
		return nil, fmt.Errorf("runs: unknown segment opening %T", spec.Opening)
	}
}

func (spec segmentSpec) rootExecutorRoutes(opening rootOpening) (*executorRoutes, error) {
	if opening.ModelOnlyInput && opening.GoalIncarnationID.IsZero() {
		return nil, errors.New("runs: model-only opening input requires a goal root")
	}
	if (len(opening.Input) > 0 || opening.ConversationInput != nil) && (opening.ConversationInput == nil ||
		opening.ConversationInput.Role != chat.RoleUser || opening.ConversationInput.Validate() != nil) {
		return nil, errors.New("runs: fresh root requires its exact composed conversation input")
	}
	opened, err := run.Admit(opening.draft(spec))
	if err != nil {
		return nil, fmt.Errorf("runs: admit root: %w", err)
	}
	owner := ExecutionRoot{SessionID: spec.SessionID, RunID: spec.RunID}
	routes := newExecutorRoutes(1)
	routes.add(spec.newRoute(owner.MemberID(), opened))
	return routes, nil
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

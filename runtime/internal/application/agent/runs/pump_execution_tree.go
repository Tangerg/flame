package runs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (s *segmentPump) commitExecutionTree(tree ExecutionTreeSettled) error {
	root := ExecutionRoot{SessionID: s.SessionID, RunID: s.RunID}
	if err := tree.validateFor(root); err != nil {
		return err
	}
	commit := ExecutionTreeCommit{Update: tree.Update, Steers: tree.Steers}
	startedRoutes, err := s.stageChildPublications(tree.Children, &commit)
	if err != nil {
		return err
	}
	projections, err := s.stageTreeFacts(tree.Facts, startedRoutes, &commit)
	if err != nil {
		return err
	}
	if err := commit.validatePublications(); err != nil {
		return err
	}
	if n := len(commit.Events); n > 0 && commit.Events[n-1].endsRoot() {
		s.admission.BeginSettlement()
	}
	if len(startedRoutes) > 0 {
		s.owner.routes.mu.Lock()
		defer s.owner.routes.mu.Unlock()
	}
	if err := s.commitBoundary(commit.Events, func(ctx context.Context) error {
		return s.segments.publications.events.CommitExecutionTree(ctx, commit)
	}); err != nil {
		return err
	}
	for _, child := range tree.Children {
		s.owner.routes.add(startedRoutes[child.MemberID])
		s.segments.publications.publishRunsMoved(s.SessionID, child.RunID)
	}
	for _, projected := range projections {
		s.publishCommitted(projected)
	}
	return nil
}

func (s *segmentPump) stageChildPublications(children []MemberBinding, commit *ExecutionTreeCommit) (map[scoperun.ProcessID]*executorRoute, error) {
	if len(children) == 0 {
		return nil, nil
	}
	started := make(map[scoperun.ProcessID]*executorRoute, len(children))
	for _, child := range children {
		if !child.MemberID.Valid() {
			return nil, errors.New("runs: child member has no process ID")
		}
		if s.owner.routes.byMember[child.MemberID] != nil || started[child.MemberID] != nil {
			return nil, fmt.Errorf("runs: child member %q already admitted", child.MemberID)
		}
		parent := s.owner.routes.byRunID[child.ParentRunID]
		if parent == nil || parent.boundary != nil {
			return nil, fmt.Errorf("runs: child member %q has no active parent", child.MemberID)
		}
		lineage, err := run.NewLineage(child.RunID, s.RunID, parent.runID, child.SpawnedByItemID)
		if err != nil {
			return nil, fmt.Errorf("runs: child member %q: %w", child.MemberID, err)
		}
		draft := run.Draft{
			RunID: child.RunID, SessionID: s.SessionID, SegmentID: newSegmentID(),
			Lineage:        lineage,
			ModelSelection: parent.reducer.cfg.Opened.ModelSelection(), CreatedAt: parent.reducer.now(),
		}
		admission, err := run.Admit(draft)
		if err != nil {
			return nil, fmt.Errorf("runs: admit child member %q: %w", child.MemberID, err)
		}
		commit.Children = append(commit.Children, admission)
		route := s.newRoute(child.MemberID, admission.State())
		route.reducer.start(time.Now())
		started[child.MemberID] = route
	}
	return started, nil
}

func (s *segmentPump) stageTreeFacts(facts []ExecutorEvent, startedRoutes map[scoperun.ProcessID]*executorRoute, commit *ExecutionTreeCommit) ([]routedProjection, error) {
	var projections []routedProjection
	staged := make(map[*executorRoute]*reducer)
	unfinishedChildren := s.owner.routes.unfinishedCount() - 1 + len(startedRoutes)
	for _, event := range facts {
		route, err := s.treeFactRoute(event, startedRoutes)
		if err != nil {
			return nil, err
		}
		fact, ok := event.Payload.(ExecutionFact)
		if !ok {
			return nil, fmt.Errorf("runs: execution tree carries %T", event.Payload)
		}
		candidate := staged[route]
		if candidate == nil {
			candidate = route.reducer.clone()
		}
		projected, err := s.project(route, candidate, fact)
		if err != nil {
			return nil, err
		}
		if projected.commit == nil {
			return nil, fmt.Errorf("runs: tree settlement %T has no durable projection", fact)
		}
		if projected.commit.EndsRun() {
			if route == s.owner.routes.root {
				if unfinishedChildren != 0 {
					return nil, errors.New("runs: root terminal precedes child terminals")
				}
			} else {
				unfinishedChildren--
			}
		}
		commit.Events = append(commit.Events, *projected.commit)
		staged[route] = candidate
		projections = append(projections, projected)
	}
	return projections, nil
}

func (s *segmentPump) treeFactRoute(event ExecutorEvent, startedRoutes map[scoperun.ProcessID]*executorRoute) (*executorRoute, error) {
	route := startedRoutes[event.MemberID]
	if route == nil {
		var err error
		route, err = s.owner.routes.resolve(event.MemberID)
		if err != nil {
			return nil, err
		}
	}
	switch event.Payload.(type) {
	case ToolResultCommitted, SegmentEnded:
	default:
		return nil, fmt.Errorf("runs: unsupported tree settlement fact %T", event.Payload)
	}
	return route, nil
}

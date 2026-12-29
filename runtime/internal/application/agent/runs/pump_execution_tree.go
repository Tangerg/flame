package runs

import (
	"errors"
	"fmt"
)

func (s *segmentPump) commitExecutionTree(tree ExecutionTreeSettled) error {
	root := ExecutionRoot{SessionID: s.spec.SessionID, RunID: s.spec.RunID}
	if err := tree.validateFor(root); err != nil {
		return err
	}
	commit := ExecutionTreeCommit{Update: tree.Update, Context: tree.Context, Steers: tree.Steers}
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
		s.spec.admission.BeginSettlement()
	}
	write := func() error { return s.segments.publications.events.CommitExecutionTree(s.ownerCtx, commit) }
	if err := commitRunBoundary(s.ownerCtx, s.spec.SessionID, s.spec.RunID, write, commit.durability()); err != nil {
		return err
	}
	s.settleChildStarts(commit)
	for _, projected := range projections {
		s.publisher.publishCommitted(projected)
	}
	return nil
}

func (s *segmentPump) stageChildPublications(publications []ChildRunPublication, commit *ExecutionTreeCommit) (map[string]*executorRoute, error) {
	if len(publications) == 0 {
		return nil, nil
	}
	startedRoutes := make(map[string]*executorRoute)
	seen := make(map[string]struct{})
	for _, publication := range publications {
		if _, duplicate := seen[publication.Binding.MemberID]; duplicate {
			return nil, errors.New("runs: duplicate child publication")
		}
		seen[publication.Binding.MemberID] = struct{}{}
		if err := publication.Binding.Validate(); err != nil {
			return nil, err
		}
		if !publication.Outcome.Valid() {
			return nil, errors.New("runs: invalid child publication outcome")
		}
		managed := s.childStarts[publication.Binding.MemberID]
		if managed == nil || managed.reservation.Binding() != publication.Binding {
			return nil, errors.New("runs: published child has no matching reservation")
		}
		if managed.outcome.Valid() {
			if managed.outcome != publication.Outcome {
				return nil, errors.New("runs: contradictory child publication")
			}
			continue
		}
		if publication.Outcome != ChildRunStarted {
			commit.AbortedChildren = append(commit.AbortedChildren, managed.reservation)
			continue
		}
		if managed.route == nil {
			if err := s.openChild(managed); err != nil {
				return nil, err
			}
		}
		commit.StartedChildren = append(commit.StartedChildren, StartedChildRun{reservation: managed.reservation, opening: managed.opening})
		startedRoutes[managed.reservation.MemberID] = managed.route
	}
	return startedRoutes, nil
}

func (s *segmentPump) stageTreeFacts(facts []ExecutorEvent, startedRoutes map[string]*executorRoute, commit *ExecutionTreeCommit) ([]routedProjection, error) {
	var projections []routedProjection
	staged := make(map[*executorRoute]*reducer)
	unfinishedChildren := s.routes.unfinishedCount() - 1 + len(startedRoutes)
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
		batch, err := candidate.reduce(fact)
		if err != nil {
			return nil, err
		}
		projected := routedProjection{route: route, next: candidate, reduction: batch}
		if err := s.publisher.prepareFact(projected); err != nil {
			return nil, err
		}
		if projected.commit == nil {
			return nil, fmt.Errorf("runs: tree settlement %T has no durable projection", fact)
		}
		if projected.commit.EndsRun() {
			if route == s.routes.root {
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

func (s *segmentPump) treeFactRoute(event ExecutorEvent, startedRoutes map[string]*executorRoute) (*executorRoute, error) {
	route := startedRoutes[event.MemberID]
	if route == nil {
		var err error
		route, err = s.routes.resolve(event.MemberID)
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

func (s *segmentPump) settleChildStarts(commit ExecutionTreeCommit) {
	for _, reservation := range commit.AbortedChildren {
		s.childStarts[reservation.MemberID].outcome = ChildRunStartAborted
	}
	for _, started := range commit.StartedChildren {
		child := s.childStarts[started.reservation.MemberID]
		child.outcome = ChildRunStarted
		child.route.segmentStartedAt = s.segments.publications.nowUTC()
		s.routes.add(child.route)
		s.segments.publications.publishRunMoved(s.spec.SessionID, child.route.runID)
	}
}

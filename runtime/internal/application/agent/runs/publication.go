package runs

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
)

type routedProjection struct {
	route *executorRoute
	next  *reducer
	reduction
}

func (s *segmentPump) project(route *executorRoute, next *reducer, fact ExecutionFact) (routedProjection, error) {
	batch, err := next.reduce(fact)
	if err != nil {
		return routedProjection{}, err
	}
	if err := batch.validateRoute(route, s.spec.SessionID); err != nil {
		return routedProjection{}, err
	}
	if batch.commit != nil {
		if err := batch.commit.Validate(); err != nil {
			return routedProjection{}, fmt.Errorf("runs: validate execution fact: %w", err)
		}
	}
	return routedProjection{route: route, next: next, reduction: batch}, nil
}

func (s *segmentPump) publishFact(route *executorRoute, next *reducer, fact ExecutionFact) error {
	p, err := s.project(route, next, fact)
	if err != nil {
		return err
	}
	if commit := p.commit; commit != nil {
		if commit.endsRoot() {
			s.spec.admission.BeginSettlement()
		}
		if err := s.commitBoundary([]EventCommit{*commit}, func(ctx context.Context) error {
			return s.segments.publications.events.CommitEvent(ctx, *commit)
		}); err != nil {
			return fmt.Errorf("runs: commit execution fact for run %q: %w", commit.RunID, err)
		}
	}
	s.publishCommitted(p)
	return nil
}

func (s *segmentPump) publishCommitted(p routedProjection) {
	pub := &s.segments.publications
	p.route.reducer = p.next
	commit := p.commit
	if commit != nil {
		if len(commit.ToolInvocations) > 0 {
			pub.invalidations.Notify(invalidation.InSession(invalidation.Usage, commit.SessionID, commit.RunID))
		}
		if len(commit.Items) != 0 {
			pub.publishView(s.spec.SessionID)
		}
		for _, write := range commit.Items {
			pub.previews.settled(commit.SessionID, write.Item().ID())
		}
		if commit.EndsRun() {
			p.route.settle(commit.Run)
			pub.previews.discard(commit.SessionID, commit.RunID)
		}
	}
	if p.preview != nil {
		pub.previews.publish(s.spec.SessionID, s.spec.RunID, p.route.runID, *p.preview)
	}
	if p.fileChange != nil {
		pub.fileChanges(*p.fileChange)
	}
	if commit != nil && commit.EndsRun() {
		pub.publishRunsMoved(s.spec.SessionID, p.route.runID)
		if commit.ChargesGoal() {
			pub.publishGoalMoved(s.spec.SessionID)
		}
	}
}

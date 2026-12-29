package runs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"go.opentelemetry.io/otel/trace"
)

func (s *segmentPump) fail(err error) {
	if s.ctx.Err() == nil && s.ownerCtx.Err() == nil {
		trace.SpanFromContext(s.ctx).RecordError(err)
		s.routes.abortUnfinished(err)
	}
}

func (s *segmentPump) finish() {
	<-s.owner.activation.done
	s.owner.observation.Lock()
	defer s.owner.observation.Unlock()
	// Deferred so a terminal projection that cannot complete still ends the Segment
	// for callers waiting on the owner.
	defer s.finishBoundary()
	defer s.releaseExecutorTree()
	for _, route := range s.routes.byMember {
		s.segments.publications.previews.discard(s.spec.SessionID, route.runID)
	}
	for memberID, managed := range s.childStarts {
		if !managed.outcome.Valid() {
			s.abortPreparedChildStart(managed.prepared)
		}
		delete(s.childStarts, memberID)
	}
	if !s.routes.root.boundary.closed() {
		s.synthesizeUnfinished()
	}
}

func (s *segmentPump) releaseExecutorTree() {
	if s.routes.root.boundary != boundaryParked {
		s.tearDownExecutor()
	}
}

// Children close in canonical postorder and the root only if every child did, so
// persistence never shows a closed tree with a live descendant.
func (s *segmentPump) synthesizeUnfinished() {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ownerCtx), runCleanupTimeout)
	defer cancel()
	ordered, err := s.routes.unfinishedInPostorder()
	childrenClosed := err == nil
	if err != nil {
		s.fail(fmt.Errorf("runs: order unfinished tree for terminal synthesis: %w", err))
	}
	for _, route := range ordered {
		if route != s.routes.root {
			childrenClosed = s.synthesizeRoute(ctx, route) && childrenClosed
		}
	}
	if childrenClosed && !s.routes.root.boundary.closed() {
		s.synthesizeRoute(ctx, s.routes.root)
	}
}

func (s *segmentPump) synthesizeRoute(ctx context.Context, route *executorRoute) bool {
	next := route.reducer.clone()
	var reductions reduction
	var err error
	if route == s.routes.root && s.deferredRootTerminal != nil {
		reductions, err = next.reduce(s.deferredRootTerminal)
	} else {
		var reason string
		if stop := s.segments.registry.cancellation(route.runID, s.spec.RunID); stop != nil {
			reason = stop.reason
		}
		reductions, err = next.synthesizeTerminal(reason)
	}
	if err != nil {
		s.fail(err)
		return false
	}
	p := routedProjection{route: route, next: next, reduction: reductions}
	if err := s.publisher.publishFact(ctx, p); err != nil {
		s.fail(err)
		return false
	}
	return true
}

func (s *segmentPump) tearDownExecutor() {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ownerCtx), runCleanupTimeout)
	defer cancel()
	if err := s.segments.releases.Release(ctx, s.spec.executorRef()); err != nil && !errors.Is(err, ErrExecutorNotLive) {
		s.owner.completionErr = fmt.Errorf("runs: tear down executor %q: %w", s.spec.ExecutorID, err)
		recordRunCleanupError(ctx, s.owner.completionErr)
	}
}

func (s *segmentPump) finishBoundary() {
	// Goal driving and cancellation wait for both retirement and admission release.
	defer s.spec.admission.Finish()
	defer s.segments.registry.remove(s.owner)
	s.settleMaintenanceFence()
}

// Maintenance runs while admission still holds the Session and working tree so a
// following Run cannot write into this Run's snapshot.
func (s *segmentPump) settleMaintenanceFence() {
	boundary := s.routes.root.boundary
	if boundary != boundaryParked {
		s.owner.cancel()
	}
	if !boundary.closed() {
		s.segments.admission.ReportUnsettled()
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ownerCtx), runCleanupTimeout)
	defer cancel()
	finish := Finish{SessionID: s.spec.SessionID, RunID: s.spec.RunID, Workspace: s.spec.Workspace}
	if boundary != boundaryParked {
		terminal := s.owner.terminalRun(s.spec.RunID)
		if terminal == nil {
			recordRunCleanupError(ctx, fmt.Errorf("runs: finished root run %q has no committed outcome", s.spec.RunID))
			return
		}
		finish.ending, _ = terminal.Ending()
	}
	if err := s.segments.finalizer.Finish(ctx, finish); err != nil {
		recordRunCleanupError(ctx, err)
	}
}

func recordRunCleanupError(ctx context.Context, err error) {
	if err == nil {
		return
	}
	slog.ErrorContext(ctx, "runs: run cleanup failed", telemetry.Error(err))
	trace.SpanFromContext(ctx).RecordError(err)
}

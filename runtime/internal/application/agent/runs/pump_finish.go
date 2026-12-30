package runs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"go.opentelemetry.io/otel/trace"
)

func (s *segmentPump) fail(err error) {
	if s.ctx.Err() == nil && s.ownerCtx.Err() == nil {
		trace.SpanFromContext(s.ctx).RecordError(err)
		s.failure = &ExecutorFailed{Cause: err}
	}
}

func (s *segmentPump) finish() {
	<-s.owner.activation.done
	if err := s.owner.activation.err; err != nil && s.failure == nil {
		s.failure = &ExecutorFailed{Cause: err}
	}
	// Deferred so a terminal projection that cannot complete still ends the Segment
	// for callers waiting on the owner.
	defer s.finishBoundary()
	defer s.releaseExecutorTree()
	for _, route := range s.routes.byMember {
		s.segments.publications.previews.discard(s.spec.SessionID, route.runID)
	}
	if s.routes.root.boundary == nil {
		if err := s.endUnfinished(); err != nil {
			s.owner.completionErr = fmt.Errorf("runs: end unfinished tree: %w", err)
			recordRunCleanupError(s.ownerCtx, s.owner.completionErr)
		}
	}
}

func (s *segmentPump) releaseExecutorTree() {
	if !s.routes.root.parked() {
		s.tearDownExecutor()
	}
}

// Without an Exit append the Segment still owns every admitted member.
// No reader may see one part of this ending without the rest.
func (s *segmentPump) endUnfinished() error {
	ordered, err := s.routes.unfinishedInPostorder()
	if err != nil {
		return err
	}
	at := s.segments.publications.nowUTC()
	events := make(TreeBoundary, 0, len(ordered))
	projections := make([]routedProjection, 0, len(ordered))
	for _, route := range ordered {
		end := s.unfinishedEnding(route)
		end.Duration = route.activeDuration(at)
		p, err := s.project(route, route.reducer.clone(), end)
		if err != nil {
			return err
		}
		events = append(events, *p.commit)
		projections = append(projections, p)
	}

	ctx := s.ownerCtx
	if ctx.Err() != nil {
		var cancel context.CancelFunc
		ctx, cancel = runCleanupContext(ctx)
		defer cancel()
	}
	s.spec.admission.BeginSettlement()
	write := func() error { return s.segments.publications.events.CommitTreeEnd(ctx, events) }
	if err := commitRunBoundary(ctx, s.spec.SessionID, s.spec.RunID, write, retryUntilCommitted); err != nil {
		return err
	}
	for _, projected := range projections {
		s.publishCommitted(projected)
	}
	return nil
}

func (s *segmentPump) unfinishedEnding(route *executorRoute) SegmentEnded {
	if fault := s.failure; fault != nil {
		failure, known := fault.ModelFailures[route.memberID]
		if !known {
			failure = run.Failure{Kind: run.FailureInternal, Detail: run.Diagnostic(fault.Cause)}
		}
		return SegmentEnded{Ending: run.Failed{Failure: failure}, unknownCalls: fault.UnknownCalls}
	}
	var canceled run.Canceled
	if stop := s.segments.registry.cancellation(route.runID, s.spec.RunID); stop != nil {
		canceled.Detail = stop.reason
	}
	return SegmentEnded{Ending: canceled}
}

func (s *segmentPump) tearDownExecutor() {
	ctx, cancel := runCleanupContext(s.ownerCtx)
	defer cancel()
	if err := s.segments.releases.Release(ctx, s.spec.executorRef()); err != nil && !errors.Is(err, ErrExecutorNotLive) {
		err = fmt.Errorf("runs: tear down executor %q: %w", s.spec.ExecutorID, err)
		s.owner.completionErr = errors.Join(s.owner.completionErr, err)
		recordRunCleanupError(ctx, err)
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
	root := s.routes.root
	if !root.parked() {
		s.owner.cancel()
	}
	if root.boundary == nil {
		s.segments.admission.ReportUnsettled()
		return
	}
	ctx, cancel := runCleanupContext(s.ownerCtx)
	defer cancel()
	finish := Finish{SessionID: s.spec.SessionID, RunID: s.spec.RunID, Workspace: s.spec.Workspace}
	finish.ending, _ = root.boundary.Ending()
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

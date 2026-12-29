package runs

import (
	"context"
	"errors"
	"fmt"
	"iter"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"go.opentelemetry.io/otel/trace"
)

func (s *Segments) openSegment(reqCtx context.Context, spec segmentSpec) (*runTreeOwner, error) {
	startup, err := s.prepareSegmentStartup(reqCtx, spec)
	if err != nil {
		return nil, err
	}
	if err := startup.activate(reqCtx); err != nil {
		return nil, err
	}
	return startup.treeOwner, nil
}

type segmentStartup struct {
	segments         *Segments
	spec             segmentSpec
	taskContext      context.Context
	runContext       context.Context
	cancelRun        context.CancelFunc
	releaseTask      func()
	executorEvents   iter.Seq[ExecutorEvent]
	observationReady chan iter.Seq[ExecutorEvent]
	treeOwner        *runTreeOwner
	routes           *executorRoutes
}

func (s *Segments) prepareSegmentStartup(
	requestContext context.Context,
	spec segmentSpec,
) (*segmentStartup, error) {
	if spec.BeginExecution == nil {
		return nil, errors.New("runs: segment startup requires an execution start")
	}
	if resumption, ok := spec.Opening.(treeResumption); ok && resumption.restoresSegments(spec.RunID) {
		attempts, err := s.toolAttempts.ListOpenToolInvocations(requestContext, spec.SessionID)
		if err != nil {
			return nil, spec.staged.abandon(requestContext, err, "read restored segment tool attempts")
		}
		resumption.toolAttempts = attempts
		spec.Opening = resumption
	}
	taskContext, releaseTask, attached := s.tasks.Attach(requestContext)
	if !attached {
		return nil, spec.staged.abandon(requestContext, errClosed, "unadmitted executor")
	}
	runContext, cancelRun := context.WithCancel(taskContext)
	startup := &segmentStartup{
		segments:    s,
		spec:        spec,
		taskContext: taskContext,
		runContext:  runContext,
		cancelRun:   cancelRun,
		releaseTask: releaseTask,
	}
	var err error
	if _, deferred := spec.liveContinuationStage(); !deferred {
		startup.executorEvents, err = s.observations.Observe(runContext, spec.executorRef())
		if err != nil {
			return nil, startup.abort(err)
		}
	} else {
		startup.observationReady = make(chan iter.Seq[ExecutorEvent], 1)
		startup.executorEvents = func(yield func(ExecutorEvent) bool) {
			select {
			case events := <-startup.observationReady:
				events(yield)
			case <-runContext.Done():
			}
		}
	}
	startup.routes, err = s.openingRoutes(spec)
	if err != nil {
		return nil, startup.abort(err)
	}
	return startup, nil
}

func (s *segmentStartup) abort(cause error) error {
	s.cancelRun()
	cause = s.spec.staged.abandon(s.taskContext, cause, "unadmitted executor")
	s.releaseTask()
	return cause
}

func (s *segmentStartup) activate(requestContext context.Context) error {
	spec := s.spec
	owner, err := s.segments.registry.reserve(spec.RunID, spec.SegmentID, s.cancelRun)
	if err != nil {
		return s.abort(err)
	}
	if err := s.segments.commitOpening(requestContext, spec, s.routes); err != nil {
		s.segments.registry.remove(owner)
		owner.activation.resolve(nil, err)
		close(owner.done)
		return s.abort(err)
	}
	s.treeOwner = owner
	spec.admission.Admit(spec.SessionID)
	if spec.staged != nil {
		spec.staged.transfer()
	}
	s.markSegmentsStarted()
	if spec.restoresSegments() {
		s.segments.publications.publishRunMoved(spec.SessionID, spec.RunID)
	}
	if root, opened := spec.Opening.(rootOpening); opened {
		s.segments.namer.NameSession(s.taskContext, Opened{
			SessionID: spec.SessionID, RunID: spec.RunID, Workspace: spec.Workspace, UserText: root.OpeningUserText,
		})
	}
	// Activation can wait for a fact receipt from the pump.
	go s.beginExecution()
	go func() {
		defer s.releaseTask()
		s.segments.pump(s.runContext, s.taskContext, spec, s.executorEvents, s.treeOwner, s.routes)
	}()
	if spec.DetachActivation {
		return nil
	}
	_, err = owner.activation.wait(context.WithoutCancel(requestContext))
	return err
}

func (s *segmentStartup) markSegmentsStarted() {
	segmentStartedAt := s.segments.publications.nowUTC()
	for _, route := range s.routes.admissionOrder {
		route.segmentStartedAt = segmentStartedAt
	}
}

func (s *segmentStartup) beginExecution() {
	owner := s.treeOwner
	if owner.canceling() {
		owner.activation.resolve(nil, nil)
		s.cancelRun()
		return
	}
	if err := s.activateExecutor(s.taskContext); err != nil {
		cause := fmt.Errorf("runs: activate execution: %w", err)
		trace.SpanFromContext(s.taskContext).RecordError(cause)
		owner.observation.Lock()
		s.routes.abortUnfinished(cause)
		owner.observation.Unlock()
		s.cancelRun()
		owner.activation.resolve(nil, err)
		return
	}
	owner.activation.resolve(new(s.spec.executorRef()), nil)
}

func (s *segmentStartup) activateExecutor(ctx context.Context) error {
	if stage, deferred := s.spec.liveContinuationStage(); deferred {
		if err := stage(ctx); err != nil {
			return err
		}
		events, err := s.segments.observations.Observe(s.runContext, s.spec.executorRef())
		if err != nil {
			return err
		}
		s.observationReady <- events
	}
	return s.spec.BeginExecution(ctx)
}

func (s *Segments) commitOpening(ctx context.Context, spec segmentSpec, routes *executorRoutes) error {
	if spec.restoresSegments() {
		return nil
	}
	ordered, err := routes.unfinishedInPostorder()
	if err != nil {
		return fmt.Errorf("runs: order opening tree: %w", err)
	}
	events, err := reduceOpenings(spec, ordered)
	if err != nil {
		return err
	}
	opening, commit, err := s.openingCommit(spec, ordered, events)
	if err != nil {
		return err
	}
	if spec.CommandAcceptance != nil {
		acceptance, err := acceptCommand(spec.CommandAcceptance.Key, spec.CommandAcceptance.Fingerprint, spec.CommandAcceptance.RequestID, opening)
		if err != nil {
			return err
		}
		opening, err = opening.WithCommandAcceptance(acceptance)
		if err != nil {
			return err
		}
	}
	return commit(ctx, opening)
}

func reduceOpenings(spec segmentSpec, ordered []*executorRoute) ([]EventCommit, error) {
	events := make([]EventCommit, 0, len(ordered))
	for _, route := range ordered {
		projected, err := route.reducer.open(spec.Opening)
		if err != nil {
			return nil, fmt.Errorf("runs: reduce opening for run %q: %w", route.runID, err)
		}
		if err := projected.validateRoute(route, spec.SessionID); err != nil {
			return nil, err
		}
		if projected.commit != nil {
			events = append(events, *projected.commit)
		}
	}
	return events, nil
}

func (s *Segments) openingCommit(spec segmentSpec, ordered []*executorRoute, events []EventCommit) (OpeningCommit, func(context.Context, OpeningCommit) error, error) {
	commitID := newRunCommitID()
	switch value := spec.Opening.(type) {
	case rootOpening:
		opening, err := newAdmissionOpeningCommit(
			commitID, value.draft(spec), value.InitialSession, value.Basis, value.Actor, events,
		)
		return opening, s.publications.openings.CommitOpening, err
	case treeResumption:
		resume := run.TreeResumeDraft{Runs: make([]run.Replacement, 0, len(ordered))}
		for _, route := range ordered {
			if route.resumed == nil {
				return OpeningCommit{}, nil, fmt.Errorf("runs: resumed tree route for run %q has no resume", route.runID)
			}
			resume.Runs = append(resume.Runs, *route.resumed)
		}
		opening, err := newResumeOpeningCommit(commitID, resume, events)
		if err == nil && value.ResumeAcceptance != nil {
			opening, err = opening.WithResumeAcceptance(*value.ResumeAcceptance)
		}
		commit := s.publications.openings.CommitOpening
		if value.CommitOpening != nil {
			commit = value.CommitOpening
		}
		return opening, commit, err
	default:
		return OpeningCommit{}, nil, fmt.Errorf("runs: unknown segment opening %T", spec.Opening)
	}
}

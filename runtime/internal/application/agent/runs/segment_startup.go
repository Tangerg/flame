package runs

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
	"time"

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
	if (spec.BeginExecution == nil) == (spec.Work == nil) {
		return nil, errors.New("runs: segment startup requires one way to execute its run")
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
	if _, deferred := spec.liveContinuationStage(); spec.Work != nil {
		startup.executorEvents = spec.Work(runContext)
	} else if !deferred {
		startup.executorEvents, err = s.observations.Observe(runContext, spec.executorRef())
		if err != nil {
			return nil, startup.abort(err)
		}
	} else {
		ready := make(chan iter.Seq[ExecutorEvent], 1)
		startup.observationReady = ready
		startup.executorEvents = func(yield func(ExecutorEvent) bool) {
			select {
			case events := <-ready:
				events(yield)
			case <-runContext.Done():
			}
		}
	}
	startup.routes, err = s.openingRoutes(requestContext, spec)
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
	owner, err := s.segments.registry.reserve(s.routes, s.cancelRun)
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
	// An observer cannot place the text of a Run that it does not know as running,
	// so the Runs are announced before they can produce any.
	s.segments.publications.publishRunsMoved(spec.SessionID, slices.Collect(maps.Keys(s.routes.byRunID))...)
	if root, opened := spec.Opening.(rootOpening); opened {
		s.segments.namer.NameSession(s.taskContext, Opened{
			SessionID: spec.SessionID, RunID: spec.RunID, Workspace: spec.Workspace, UserText: root.OpeningUserText,
		})
	}
	pump := &segmentPump{
		segmentScope: spec.segmentScope,
		segments:     s.segments,
		ctx:          s.runContext,
		ownerCtx:     s.taskContext,
		events:       s.executorEvents,
		owner:        owner,
	}
	// Activation can wait for a fact receipt from the pump.
	go s.beginExecution()
	go pump.run(s.releaseTask)
	if spec.DetachActivation {
		return nil
	}
	_, err = owner.activation.wait(context.WithoutCancel(requestContext))
	return err
}

func (s *segmentStartup) markSegmentsStarted() {
	startedAt := time.Now()
	for _, route := range s.routes.byRunID {
		route.reducer.start(startedAt)
	}
}

func (s *segmentStartup) beginExecution() {
	owner := s.treeOwner
	if owner.canceling() {
		owner.activation.resolve(nil, nil)
		s.cancelRun()
		return
	}
	if s.spec.Work != nil {
		owner.activation.resolve(nil, nil)
		return
	}
	if err := s.activateExecutor(s.taskContext); err != nil {
		cause := fmt.Errorf("runs: activate execution: %w", err)
		trace.SpanFromContext(s.taskContext).RecordError(cause)
		s.cancelRun()
		owner.activation.resolve(nil, cause)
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

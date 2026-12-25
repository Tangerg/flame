package runs

import (
	"context"
	"errors"
	"fmt"
	"iter"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/samber/lo"
	"go.opentelemetry.io/otel/trace"
)

var errClosed = errors.New("runs: coordinator closed")

type Coordinator struct {
	commandAcceptances    commandAcceptanceReader
	continuation          ExecutionContinuer
	approvalRules         approvalRulePreparer
	acceptedContinuations acceptedContinuationStore
	steering              RunningExecutionSteerer
	sessionReader         sessionReader
	interrupts            requestStore
	checkpoints           WaitingCheckpointReader
	runs                  Projection
	items                 ItemProjection
	admission             *ownership.Gate
	segments              *Segments
}

type Dependencies struct {
	CommandAcceptances    commandAcceptanceReader
	Continuation          ExecutionContinuer
	ApprovalRules         approvalRulePreparer
	AcceptedContinuations acceptedContinuationStore
	Steering              RunningExecutionSteerer
	Sessions              sessionReader
	Interrupts            requestStore
	Checkpoints           WaitingCheckpointReader
	Segments              *Segments
	Runs                  Projection
	Items                 ItemProjection
	Admissions            *ownership.Gate
}

func NewCoordinator(deps Dependencies) (*Coordinator, error) {
	required := []struct {
		name  string
		value any
	}{
		{"command acceptance reader", deps.CommandAcceptances},
		{"waiting execution continuer", deps.Continuation},
		{"approval rule preparer", deps.ApprovalRules},
		{"accepted continuation store", deps.AcceptedContinuations},
		{"running execution steerer", deps.Steering},
		{"session reader", deps.Sessions},
		{"request store", deps.Interrupts},
		{"waiting checkpoint reader", deps.Checkpoints},
		{"segment supervisor", deps.Segments},
		{"run projection", deps.Runs},
		{"item projection", deps.Items},
		{"admission gate", deps.Admissions},
	}
	for _, required := range required {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("runs: %s is required", required.name)
		}
	}
	return &Coordinator{
		commandAcceptances:    deps.CommandAcceptances,
		continuation:          deps.Continuation,
		approvalRules:         deps.ApprovalRules,
		acceptedContinuations: deps.AcceptedContinuations,
		steering:              deps.Steering,
		sessionReader:         deps.Sessions,
		interrupts:            deps.Interrupts,
		checkpoints:           deps.Checkpoints,
		runs:                  deps.Runs,
		items:                 deps.Items,
		admission:             deps.Admissions,
		segments:              deps.Segments,
	}, nil
}

func (c *Segments) openSegment(reqCtx context.Context, spec segmentSpec) (*runTreeOwner, error) {
	startup, err := c.prepareSegmentStartup(reqCtx, spec)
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

func (c *Segments) prepareSegmentStartup(
	requestContext context.Context,
	spec segmentSpec,
) (*segmentStartup, error) {
	if spec.BeginExecution == nil {
		return nil, errors.New("runs: Segment startup requires an execution start")
	}
	if resumption, ok := spec.Opening.(treeResumption); ok && resumption.restoresSegments(spec.RunID) {
		attempts, err := c.toolAttempts.ListOpenToolInvocations(requestContext)
		if err != nil {
			return nil, spec.staged.abandon(requestContext, err, "read restored Segment Tool attempts")
		}
		resumption.toolAttempts = attempts
		spec.Opening = resumption
	}
	taskContext, releaseTask, attached := c.tasks.Attach(requestContext)
	if !attached {
		return nil, spec.staged.abandon(requestContext, errClosed, "unadmitted executor")
	}
	runContext, cancelRun := context.WithCancel(taskContext)
	startup := &segmentStartup{
		segments:    c,
		spec:        spec,
		taskContext: taskContext,
		runContext:  runContext,
		cancelRun:   cancelRun,
		releaseTask: releaseTask,
	}
	var err error
	if _, deferred := spec.liveContinuationStage(); !deferred {
		startup.executorEvents, err = c.observations.Observe(runContext, spec.executorRef())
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
	startup.treeOwner = newRunTreeOwner(&c.registry, spec.RunID, cancelRun)
	startup.routes, err = c.openingRoutes(spec)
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
	err := s.segments.registry.Open(Record{
		ID: spec.RunID, SegmentID: spec.SegmentID, ExecutorID: spec.ExecutorID,
	}, s.treeOwner, func() error {
		if err := s.segments.commitOpening(requestContext, spec, s.routes); err != nil {
			return err
		}
		spec.admission.Admit(spec.SessionID)
		return nil
	})
	if err != nil {
		return s.abort(err)
	}
	if spec.staged != nil {
		spec.staged.transfer()
	}
	s.markSegmentsStarted()
	if spec.restoresSegments() {
		s.segments.publications.publishRunMoved(spec.SessionID, spec.RunID)
	}
	if root, opened := spec.Opening.(rootOpening); opened {
		s.segments.namer.NameSession(s.taskContext, Opened{
			SessionID: spec.SessionID, RunID: spec.RunID, WorkspaceCWD: spec.WorkspaceCWD, UserText: root.OpeningUserText,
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
	return s.treeOwner.awaitActivation(context.WithoutCancel(requestContext))
}

func (s *segmentStartup) markSegmentsStarted() {
	segmentStartedAt := s.segments.publications.nowUTC()
	for _, route := range s.routes.admissionOrder {
		route.segmentStartedAt = segmentStartedAt
	}
}

func (s *segmentStartup) beginExecution() {
	canceled, _ := s.treeOwner.beginExecution(s.taskContext, func(ctx context.Context) error {
		err := s.activateExecutor(ctx)
		if err != nil {
			cause := fmt.Errorf("runs: activate execution: %w", err)
			trace.SpanFromContext(s.taskContext).RecordError(cause)
			s.treeOwner.observation.Lock()
			s.routes.abortUnfinished(cause)
			s.treeOwner.observation.Unlock()
			s.cancelRun()
		}
		return err
	})
	if canceled {
		s.cancelRun()
	}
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

func (c *Segments) commitOpening(ctx context.Context, spec segmentSpec, routes *executorRoutes) error {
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
	opening, commit, err := c.openingCommit(spec, ordered, events)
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
			return nil, fmt.Errorf("runs: reduce opening for Run %q: %w", route.runID, err)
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

func (c *Segments) openingCommit(spec segmentSpec, ordered []*executorRoute, events []EventCommit) (OpeningCommit, func(context.Context, OpeningCommit) error, error) {
	commitID := newRunCommitID()
	switch value := spec.Opening.(type) {
	case rootOpening:
		opening, err := newAdmissionOpeningCommit(
			commitID, value.draft(spec), value.InitialSession, value.Basis, value.Actor, events,
		)
		return opening, c.publications.openings.CommitOpening, err
	case treeResumption:
		resume := rundomain.TreeResumeDraft{Runs: make([]rundomain.Replacement, 0, len(ordered))}
		for _, route := range ordered {
			if route.resumed == nil {
				return OpeningCommit{}, nil, fmt.Errorf("runs: resumed tree route for Run %q has no resume", route.runID)
			}
			resume.Runs = append(resume.Runs, *route.resumed)
		}
		opening, err := newResumeOpeningCommit(commitID, resume, events)
		if err == nil && value.ResumeAcceptance != nil {
			opening, err = opening.WithResumeAcceptance(*value.ResumeAcceptance)
		}
		commit := c.publications.openings.CommitOpening
		if value.CommitOpening != nil {
			commit = value.CommitOpening
		}
		return opening, commit, err
	default:
		return OpeningCommit{}, nil, fmt.Errorf("runs: unknown Segment opening %T", spec.Opening)
	}
}

// Live addressing and the durable recording of a steer both ask the Run the
// same question, so they share one answer.
func RequireRunningSegment(current rundomain.Run, segmentID identity.SegmentID) error {
	if current.Lineage().IsChild() {
		return fmt.Errorf("%w: %q", transcript.ErrNotRoot, current.ID())
	}
	switch status := current.State(); status {
	case rundomain.Waiting:
		return fmt.Errorf("%w: %q", ErrRunWaiting, current.ID())
	case rundomain.Finished:
		return fmt.Errorf("%w: %q", ErrRunFinished, current.ID())
	case rundomain.Running:
	default:
		return fmt.Errorf("runs: run %q has unknown status %q", current.ID(), status)
	}
	if current.ActiveSegmentID() != segmentID {
		return fmt.Errorf("%w: run %q is executing %q", ErrStaleSegment, current.ID(), current.ActiveSegmentID())
	}
	return nil
}

func (c *Segments) addressLiveSegment(ctx context.Context, runID identity.RunID, segmentID identity.SegmentID) (liveSegment, rundomain.Run, error) {
	// Capture the owner before reading its durable state. Retirement may remove
	// the entry after the read. The captured owner remains valid.
	// Exclude openings until both reads finish so a newly committed Segment
	// cannot be paired with an absent or predecessor owner.
	c.registry.opening.RLock()
	defer c.registry.opening.RUnlock()
	live, liveFound := c.registry.Get(runID)
	run, ok, err := c.runs.Run(ctx, runID)
	if err != nil {
		return liveSegment{}, rundomain.Run{}, fmt.Errorf("runs: read run %q: %w", runID, err)
	}
	if !ok {
		return liveSegment{}, rundomain.Run{}, ErrRunNotFound
	}
	if err := RequireRunningSegment(run, segmentID); err != nil {
		return liveSegment{}, rundomain.Run{}, err
	}
	if !liveFound {
		return liveSegment{}, run, fmt.Errorf("%w: %q", ErrSegmentRecovering, segmentID)
	}
	if live.record.SegmentID != segmentID {
		return liveSegment{}, rundomain.Run{}, fmt.Errorf(
			"runs: run %q is executing segment %q but its live owner names %q",
			runID,
			segmentID,
			live.record.SegmentID,
		)
	}
	return live, run, nil
}

func (c *Segments) BeginShutdown() { c.tasks.Cancel() }

func (c *Segments) AwaitShutdown(ctx context.Context) error {
	return c.tasks.Wait(ctx)
}

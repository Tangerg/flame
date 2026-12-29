package runs

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"go.opentelemetry.io/otel/trace"
)

func (s *Segments) pump(
	ctx context.Context,
	ownerCtx context.Context,
	spec segmentSpec,
	executorEvents iter.Seq[ExecutorEvent],
	owner *runTreeOwner,
	routes *executorRoutes,
) {
	pump := &segmentPump{
		segments: s,
		ctx:      ctx,
		ownerCtx: ownerCtx,
		spec:     spec,
		events:   executorEvents,
		owner:    owner,
		routes:   routes,
	}
	pump.publisher = treePublisher{publications: &s.publications, rootSpec: spec, owner: owner}
	defer pump.recoverAbandonedRun()
	pump.run()
}

type segmentPump struct {
	segments  *Segments
	ctx       context.Context
	ownerCtx  context.Context
	spec      segmentSpec
	events    iter.Seq[ExecutorEvent]
	owner     *runTreeOwner
	routes    *executorRoutes
	publisher treePublisher

	childStarts          map[string]*childStart
	deferredRootTerminal ExecutionFact
}

func (s *segmentPump) run() {
	defer close(s.owner.done)
	defer s.finish()
	defer s.recoverProjectionDefect()
	for event := range s.events {
		if !s.processEvent(event) {
			return
		}
	}
}

func refuseEvent(payload executorPayload, cause error) {
	switch pending := payload.(type) {
	case executionFactCommit:
		pending.complete(CallAdmission{}, cause)
	case childRunReservationRequest:
		if claimed, ok := pending.exchange.claim(); ok {
			claimed.settle(ChildRunBinding{}, cause)
		}
	}
}

// A rejected write still yields the executor's settlement; stopping here would
// tear down the only source able to report it.
func (s *segmentPump) commitAuthoritative(memberID string, commit executionFactCommit) bool {
	admission, err := s.handleAuthoritativeFact(memberID, commit.fact)
	commit.complete(admission, err)
	if err == nil && s.routes.root.boundary.closed() {
		// Scope still has to acknowledge its Exit append and close the
		// stream before the Run owner can release that writer.
		_, settlingTree := commit.fact.(ExecutionTreeSettled)
		return settlingTree
	}
	return true
}

func (s *segmentPump) processEvent(event ExecutorEvent) bool {
	s.owner.observation.Lock()
	defer s.owner.observation.Unlock()
	if s.routes.root.boundary.closed() {
		refuseEvent(event.Payload, ErrFinished)
		return true
	}
	if err := event.Validate(); err != nil {
		refuseEvent(event.Payload, err)
		s.fail(err)
		return false
	}
	if request, reserving := event.Payload.(childRunReservationRequest); reserving {
		if claimed, ok := request.exchange.claim(); ok {
			binding, err := s.reserveChild(event.MemberID, request)
			claimed.settle(binding, err)
		}
		return true
	}
	if commit, authoritative := event.Payload.(executionFactCommit); authoritative {
		return s.commitAuthoritative(event.MemberID, commit)
	}
	if barrier, interrupted := event.Payload.(TreeInterrupted); interrupted {
		return s.handleTreeBarrier(event, barrier)
	}
	executionFact, ok := event.Payload.(ExecutionFact)
	if !ok {
		s.fail(fmt.Errorf("runs: unsupported executor payload %T", event.Payload))
		return false
	}
	if _, ok := executionFact.(CompactionBoundary); ok {
		s.fail(errors.New("runs: compaction requires a commit receipt"))
		return false
	}
	if _, unacknowledged := executionFact.(ToolResultCommitted); unacknowledged {
		s.fail(errors.New("runs: tool result publication requires a commit receipt"))
		return false
	}
	keep, err := s.handleExecutionFact(event.MemberID, executionFact)
	if err != nil {
		s.fail(err)
		return false
	}
	return keep
}

func (s *segmentPump) abortChildStart(reservation ChildRunStartReservation) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ownerCtx), runCleanupTimeout)
	defer cancel()
	recordRunCleanupError(ctx, s.segments.childStarts.AbortChildRunStart(ctx, reservation))
}

func (s *segmentPump) authoritativeRoute(memberID string, fact ExecutionFact) (*executorRoute, error) {
	route, err := s.routes.resolve(memberID)
	if err != nil {
		return nil, err
	}
	if prepared, ok := fact.(ToolCallPrepared); ok {
		if err := prepared.Context.ValidateOwnership(s.routes.root.memberID, s.spec.SessionID); err != nil {
			return nil, err
		}
	}
	return route, nil
}

func (s *segmentPump) handleAuthoritativeFact(memberID string, fact ExecutionFact) (CallAdmission, error) {
	var admission CallAdmission
	if tree, ok := fact.(ExecutionTreeSettled); ok {
		return admission, s.commitExecutionTree(tree)
	}
	route, err := s.authoritativeRoute(memberID, fact)
	if err != nil {
		return admission, err
	}
	if engineEventEndsSegment(fact) {
		if route == s.routes.root && s.routes.unfinishedCount() > 1 {
			return admission, errors.New("runs: authoritative root terminal precedes children")
		}
		_, err := s.projectFact(route, fact)
		return admission, err
	}
	speculative := route.reducer.clone()
	batch, err := speculative.reduce(fact)
	if err != nil {
		return admission, err
	}
	p := routedProjection{route: route, next: speculative, reduction: batch}
	if err := s.publisher.publishFact(s.ownerCtx, p); err != nil {
		return admission, err
	}
	var call string
	switch f := fact.(type) {
	case ModelCallStarted:
		// Model calls do not open Tool Items.
	case ToolCallStarted:
		call = f.CallID
	case ToolCallPrepared:
		call = f.Start.CallID
	default:
		return admission, nil
	}
	if call != "" {
		// Only the committed reducer knows the Item reused after an approval or restart.
		item, ok := speculative.openToolItemID(call)
		if !ok {
			return admission, fmt.Errorf("runs: committed tool %q has no open item", call)
		}
		admission.memberID = route.memberID
		admission.toolItem = item
	}
	// A stop is registered before its asynchronous delivery to Scope.
	admission.stop = s.segments.registry.cancellation(route.runID, s.spec.RunID)
	return admission, nil
}

func (s *segmentPump) handleTreeBarrier(event ExecutorEvent, barrier TreeInterrupted) bool {
	root, err := s.routes.resolve(event.MemberID)
	if err != nil {
		s.fail(err)
		return false
	}
	if root != s.routes.root {
		s.fail(errors.New("runs: tree interrupt must be emitted by the root executor member"))
		return false
	}
	if err := s.publisher.publishTreeBarrier(s.ownerCtx, s.routes, barrier, s.segments.publications.nowUTC()); err != nil {
		s.fail(err)
		return false
	}
	return root.boundary != boundaryParked
}

func (s *segmentPump) handleExecutionFact(memberID string, executionFact ExecutionFact) (bool, error) {
	route, err := s.routes.resolve(memberID)
	if err != nil {
		return false, err
	}
	if route == s.routes.root {
		if s.deferredRootTerminal != nil {
			return false, fmt.Errorf("runs: root run %q reported %T after its segment already ended", route.runID, executionFact)
		}
		if engineEventEndsSegment(executionFact) && s.routes.unfinishedCount() > 1 {
			s.deferredRootTerminal = executionFact
			return true, nil
		}
	}
	return s.projectFact(route, executionFact)
}

func (s *segmentPump) projectFact(route *executorRoute, executionFact ExecutionFact) (bool, error) {
	projecting := route.reducer
	terminalFact := engineEventEndsSegment(executionFact)
	if terminalFact {
		projecting = route.reducer.clone()
		if projecting == nil {
			return false, fmt.Errorf("runs: run %q has no cloneable terminal reducer", route.runID)
		}
	}
	reductions, err := projecting.reduce(executionFact)
	if err != nil {
		return false, err
	}
	p := routedProjection{route: route, next: projecting, reduction: reductions}
	if err := s.publisher.publishFact(s.ownerCtx, p); err != nil {
		return false, err
	}
	if route != s.routes.root {
		return s.resumeDeferredRootTerminal()
	}
	return !s.routes.root.boundary.closed(), nil
}

// A non-authoritative executor may report the root boundary before its children;
// synthesizing it would discard the root's outcome, so the exact fact is held
// until the children finish.
func (s *segmentPump) resumeDeferredRootTerminal() (bool, error) {
	if s.deferredRootTerminal == nil || s.routes.unfinishedCount() != 1 {
		return true, nil
	}
	held := s.deferredRootTerminal
	s.deferredRootTerminal = nil
	return s.projectFact(s.routes.root, held)
}

// Deferred directly so recover() sees the panic; it keeps one Run's impossible
// state from ending every other Run in the process.
func (s *segmentPump) recoverProjectionDefect() {
	recovered := recover()
	if recovered == nil {
		return
	}
	slog.ErrorContext(s.ownerCtx, "runs: run projection panicked",
		telemetry.SessionID(s.spec.SessionID), telemetry.RunID(s.spec.RunID),
		telemetry.Panic(recovered))
	defect := fmt.Errorf("runs: run %q projection panicked: %v", s.spec.RunID, recovered)
	trace.SpanFromContext(s.ownerCtx).RecordError(defect)
	s.fail(defect)
}

func (s *segmentPump) recoverAbandonedRun() {
	recovered := recover()
	if recovered == nil {
		return
	}
	slog.ErrorContext(s.ownerCtx, "runs: run projection abandoned its run",
		telemetry.SessionID(s.spec.SessionID), telemetry.RunID(s.spec.RunID),
		telemetry.Panic(recovered))
	trace.SpanFromContext(s.ownerCtx).RecordError(
		fmt.Errorf("runs: run %q projection abandoned its run: %v", s.spec.RunID, recovered),
	)
}

func engineEventEndsSegment(event ExecutionFact) bool {
	switch event.(type) {
	case SegmentEnded:
		return true
	default:
		return false
	}
}

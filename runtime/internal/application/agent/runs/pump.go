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
) {
	pump := &segmentPump{
		segments: s,
		ctx:      ctx,
		ownerCtx: ownerCtx,
		spec:     spec,
		events:   executorEvents,
		owner:    owner,
		routes:   owner.routes,
	}
	defer pump.recoverAbandonedRun()
	pump.run()
}

type segmentPump struct {
	segments *Segments
	ctx      context.Context
	ownerCtx context.Context
	spec     segmentSpec
	events   iter.Seq[ExecutorEvent]
	owner    *runTreeOwner
	routes   *executorRoutes

	failure *ExecutorFailed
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
	if pending, ok := payload.(executionFactCommit); ok {
		pending.complete(CallAdmission{}, cause)
	}
}

func (s *segmentPump) processEvent(event ExecutorEvent) bool {
	if s.routes.root.boundary != nil {
		refuseEvent(event.Payload, ErrFinished)
		return true
	}
	if err := s.owner.completionErr; err != nil {
		refuseEvent(event.Payload, err)
		return true
	}
	if err := event.Validate(); err != nil {
		refuseEvent(event.Payload, err)
		s.fail(err)
		return false
	}
	switch payload := event.Payload.(type) {
	case executionFactCommit:
		admission, err := s.handleAuthoritativeFact(event.MemberID, payload.fact)
		payload.complete(admission, err)
		// The writer must receive its append result and close the stream,
		// including after the root exit or a rejected write.
		return true
	case TreeInterrupted:
		return s.handleTreeBarrier(event, payload)
	case ExecutorFailed:
		if event.MemberID != s.routes.root.memberID {
			s.fail(errors.New("runs: only the root can report an executor failure"))
		} else {
			s.failure = &payload
		}
		return false
	case ExecutionFact:
		if err := s.handleNotification(event.MemberID, payload); err != nil {
			s.fail(err)
			return false
		}
		return true
	default:
		s.fail(fmt.Errorf("runs: unsupported executor payload %T", event.Payload))
		return false
	}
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
	if err := s.publishFact(route, route.reducer.clone(), fact); err != nil {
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
		item, ok := route.reducer.openToolItemID(call)
		if !ok {
			return admission, fmt.Errorf("runs: committed tool %q has no open item", call)
		}
		admission.runID = route.runID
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
	if err := s.publishTreeBarrier(barrier); err != nil {
		s.fail(err)
		return false
	}
	return !root.parked()
}

func (s *segmentPump) handleNotification(memberID string, fact ExecutionFact) error {
	switch fact.(type) {
	case MessageDelta, ReasoningDelta, ToolOutputDelta, ToolCallStarted:
	default:
		return fmt.Errorf("runs: %T requires a commit receipt", fact)
	}
	route, err := s.routes.resolve(memberID)
	if err != nil {
		return err
	}
	return s.publishFact(route, route.reducer, fact)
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

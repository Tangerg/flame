package runs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/telemetry"
	scoperun "github.com/Tangerg/scope/agent/run"
	"go.opentelemetry.io/otel/trace"
)

type segmentPump struct {
	segmentScope
	segments    *Segments
	ctx         context.Context
	ownerCtx    context.Context
	observation ExecutionObservation
	owner       *runTreeOwner

	failure *ExecutorFailed
}

func (s *segmentPump) run(releaseTask func()) {
	defer releaseTask()
	defer s.recoverAbandonedRun()
	defer close(s.owner.done)
	defer s.finish()
	defer s.recoverProjectionDefect()
	if s.observation.Detach != nil {
		defer s.observation.Detach()
	}
	for event := range s.observation.Events {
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
	if s.owner.routes.root.boundary != nil {
		refuseEvent(event.Payload, ErrFinished)
		return true
	}
	if err := s.owner.completionErr; err != nil {
		refuseEvent(event.Payload, err)
		return true
	}
	switch payload := event.Payload.(type) {
	case nil:
		s.fail(errors.New("executor event payload is required"))
		return false
	case executionFactCommit:
		admission, err := s.handleAuthoritativeFact(event.MemberID, payload.fact)
		payload.complete(admission, err)
		// The writer must receive its append result and close the stream,
		// including after the root exit or a rejected write.
		return true
	case TreeInterrupted:
		return s.handleTreeBarrier(event, payload)
	case ExecutorFailed:
		if event.MemberID != s.owner.routes.root.memberID {
			s.fail(errors.New("runs: only the root can report an executor failure"))
		} else {
			s.failure = &payload
		}
		return false
	default:
		if err := s.handleNotification(event); err != nil {
			s.fail(err)
			return false
		}
		return true
	}
}

func (s *segmentPump) handleAuthoritativeFact(memberID scoperun.ProcessID, fact ExecutionFact) (CallAdmission, error) {
	var admission CallAdmission
	route, err := s.owner.routes.resolve(memberID)
	if err != nil {
		return admission, err
	}
	switch f := fact.(type) {
	case ExecutionTreeSettled:
		if route != s.owner.routes.root {
			return admission, errors.New("runs: only the root can settle the execution tree")
		}
		return admission, s.commitExecutionTree(f)
	case ToolCallPrepared:
		if err := f.Context.ValidateOwnership(s.owner.routes.root.memberID, s.SessionID); err != nil {
			return admission, err
		}
	}
	if err := s.publishFact(route, fact); err != nil {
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
	admission.stop = s.owner.registry.cancellation(route.runID, s.RunID)
	return admission, nil
}

func (s *segmentPump) handleTreeBarrier(event ExecutorEvent, barrier TreeInterrupted) bool {
	root, err := s.owner.routes.resolve(event.MemberID)
	if err != nil {
		s.fail(err)
		return false
	}
	if root != s.owner.routes.root {
		s.fail(errors.New("runs: tree interrupt must be emitted by the root executor member"))
		return false
	}
	if err := s.publishTreeBarrier(barrier); err != nil {
		s.fail(err)
		return false
	}
	return !root.parked()
}

func (s *segmentPump) handleNotification(event ExecutorEvent) error {
	route, err := s.owner.routes.resolve(event.MemberID)
	if err != nil {
		return err
	}
	if start, ok := event.Payload.(ToolCallStarted); ok {
		// Reopening a delegate call has no dispatcher waiting for admission.
		return s.publishFact(route, start)
	}
	preview, err := route.reducer.stream(event.Payload)
	if err != nil {
		return err
	}
	if preview.text != "" {
		s.segments.publications.previews.publish(s.SessionID, s.RunID, route.runID, preview)
	}
	return nil
}

// Deferred directly so recover() sees the panic; it keeps one Run's impossible
// state from ending every other Run in the process.
func (s *segmentPump) recoverProjectionDefect() {
	recovered := recover()
	if recovered == nil {
		return
	}
	slog.ErrorContext(s.ownerCtx, "runs: run projection panicked",
		telemetry.SessionID(s.SessionID), telemetry.RunID(s.RunID),
		telemetry.Panic(recovered))
	defect := fmt.Errorf("runs: run %q projection panicked: %v", s.RunID, recovered)
	trace.SpanFromContext(s.ownerCtx).RecordError(defect)
	s.fail(defect)
}

func (s *segmentPump) recoverAbandonedRun() {
	recovered := recover()
	if recovered == nil {
		return
	}
	slog.ErrorContext(s.ownerCtx, "runs: run projection abandoned its run",
		telemetry.SessionID(s.SessionID), telemetry.RunID(s.RunID),
		telemetry.Panic(recovered))
	trace.SpanFromContext(s.ownerCtx).RecordError(
		fmt.Errorf("runs: run %q projection abandoned its run: %v", s.RunID, recovered),
	)
}

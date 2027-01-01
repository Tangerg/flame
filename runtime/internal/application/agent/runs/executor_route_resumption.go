package runs

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (s *Segments) resumedExecutorRoutes(ctx context.Context, spec segmentSpec, continuation *treeContinuation) (*executorRoutes, error) {
	if err := validateResumedRouteRequest(spec, continuation); err != nil {
		return nil, err
	}
	routes := newExecutorRoutes(len(continuation.continuations))
	resumedAt := treeTime(maps.Values(continuation.runs))
	for _, member := range continuation.continuations {
		route, err := spec.resumedRoute(continuation.runs[member.RunID], member.MemberID, resumedAt)
		if err != nil {
			return nil, err
		}
		routes.add(route)
	}
	if err := routes.bindResumedTools(continuation); err != nil {
		return nil, fmt.Errorf("runs: bind resumed tools: %w", err)
	}
	if spec.restoresSegments() {
		attempts, err := s.toolAttempts.ListOpenToolInvocations(ctx, spec.SessionID)
		if err != nil {
			return nil, err
		}
		if err := routes.restoreAttempts(attempts, continuation.recoveredTools); err != nil {
			return nil, err
		}
	}
	return routes, nil
}

func validateResumedRouteRequest(spec segmentSpec, continuation *treeContinuation) error {
	if continuation == nil {
		return errors.New("runs: resumed routes require a tree continuation")
	}
	if err := continuation.validate(); err != nil {
		return fmt.Errorf("runs: build resumed routes: %w", err)
	}
	if continuation.rootRunID != spec.RunID || continuation.sessionID() != spec.SessionID {
		return fmt.Errorf(
			"runs: resumed route scope %q/%q does not match continuation %q/%q",
			spec.SessionID,
			spec.RunID,
			continuation.sessionID(),
			continuation.rootRunID,
		)
	}
	if spec.SegmentID.IsZero() {
		return errors.New("runs: resumed root segment id is required")
	}
	return nil
}

func (spec segmentSpec) resumedRoute(opened run.Run, memberID scoperun.ProcessID, at time.Time) (*executorRoute, error) {
	var resumed *run.Replacement
	if spec.restoresSegments() {
		if opened.State() != run.Running {
			return nil, errors.New("runs: accepted member is not running")
		}
	} else {
		segmentID := spec.SegmentID
		if opened.Lineage().IsChild() {
			segmentID = newSegmentID()
		}
		replacement, err := opened.Replace().Resume(segmentID, at)
		if err != nil {
			return nil, fmt.Errorf("runs: resume run %q: %w", opened.ID(), err)
		}
		resumed, opened = &replacement, replacement.State()
	}
	route := spec.newRoute(memberID, opened)
	route.resumed = resumed
	return route, nil
}

func (e *executorRoutes) restoreAttempts(attempts []OwnedToolAttempt, recovered []RecoveredTool) error {
	for _, attempt := range attempts {
		route := e.byRunID[attempt.RunID]
		if route == nil || route.segmentID != attempt.SegmentID {
			continue
		}
		r := route.reducer
		if attempt.StartedAt.After(r.origin) {
			r.origin = attempt.StartedAt
		}
		if r.restoredToolAttempts == nil {
			r.restoredToolAttempts = make(map[string]OwnedToolAttempt)
		}
		r.restoredToolAttempts[attempt.CallID] = attempt
	}
	for _, tool := range recovered {
		route := e.byRunID[tool.Invocation.RunID]
		if route == nil || route.segmentID != tool.Invocation.SegmentID {
			return errors.New("runs: recovered tool changed its owner")
		}
		if err := route.reducer.adoptToolAttempt(tool.Start, tool.Invocation); err != nil {
			return err
		}
	}
	return nil
}

package runs

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
)

func (s *segmentStartup) prepareResumption(ctx context.Context, value treeResumption) error {
	continuation := value.Continuation
	if err := validateResumedRouteRequest(s.spec, continuation); err != nil {
		return err
	}
	s.routes = newExecutorRoutes(len(continuation.continuations))
	restoring := continuation.runs[s.spec.RunID].State() == run.Running
	if restoring {
		for _, member := range continuation.continuations {
			opened := continuation.runs[member.RunID]
			if opened.State() != run.Running {
				return errors.New("runs: accepted member is not running")
			}
			s.routes.add(s.spec.newRoute(member.MemberID, opened))
		}
	} else if err := s.resumeWaitingTree(value); err != nil {
		return err
	}
	if err := s.routes.bindResumedTools(continuation); err != nil {
		return fmt.Errorf("runs: bind resumed tools: %w", err)
	}
	if !restoring {
		return nil
	}
	attempts, err := s.segments.toolAttempts.ListOpenToolInvocations(ctx, s.spec.SessionID)
	if err != nil {
		return err
	}
	return s.routes.restoreAttempts(attempts, continuation.recoveredTools)
}

func (s *segmentStartup) resumeWaitingTree(value treeResumption) error {
	continuation := value.Continuation
	members := make([]run.ResumeMember, len(continuation.continuations))
	for index, member := range continuation.continuations {
		parked := continuation.runs[member.RunID]
		segmentID := s.spec.SegmentID
		if parked.Lineage().IsChild() {
			segmentID = newSegmentID()
		}
		members[index] = run.ResumeMember{Parked: parked, SegmentID: segmentID}
	}
	resume, err := run.ResumeTree(members, treeTime(maps.Values(continuation.runs)))
	if err != nil {
		return err
	}
	for index, change := range resume.Replacements() {
		s.routes.add(s.spec.newRoute(continuation.continuations[index].MemberID, change.State()))
	}
	if commit := value.CommitResume; commit != nil {
		s.commit = func(ctx context.Context) error { return commit(ctx, resume) }
		return nil
	}
	opening, err := newResumeOpeningCommit(resume, value)
	if err != nil {
		return err
	}
	return s.stageOpening(opening)
}

func validateResumedRouteRequest(spec segmentSpec, continuation *treeContinuation) error {
	if continuation == nil {
		return errors.New("runs: resumed routes require a tree continuation")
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

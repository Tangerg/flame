package delivery

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *handler) acceptCancellation(ctx context.Context, in protocol.CancelRunRequest, intent runs.CommandIdentity) (*runs.Cancellation, error) {
	id, err := runParameter(in.RunID)
	if err != nil {
		return nil, err
	}
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	if in.HistoryID == "" || in.Condition == "" {
		return nil, protocol.ErrInvalidParams
	}
	child := matchesCondition(s.actions.cancelAction(ctx, in.SessionKey, in.RunID, true), in.Condition)
	if !child && !matchesCondition(s.actions.cancelAction(ctx, in.SessionKey, in.RunID, false), in.Condition) {
		return nil, protocol.ErrConditionStale
	}
	stop, err := s.RunCancellations.Accept(ctx, runs.CancelCommand{
		Identity: intent, RunID: id, Reason: in.Reason,
		Address: runs.CancellationAddress{SessionID: sessionID, HistoryID: in.HistoryID, Child: child},
	})
	return stop, wireCancellationError(err)
}

// The deadline ends observation, never the stop or its acknowledgement.
func waitForStop(ctx context.Context, stop *runs.Cancellation, wait time.Duration) error {
	if stop == nil || wait == 0 {
		return nil
	}
	waiting, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if err := stop.Wait(waiting); err != nil && !errors.Is(err, context.Cause(waiting)) {
		return protocol.WithRegistration(projectError(wireCancellationError(err)), true)
	}
	return nil
}

func wireCancellationError(err error) error {
	switch {
	case errors.Is(err, runs.ErrCancellationTargetChanged):
		return protocol.ErrHistoryChanged
	case errors.Is(err, runs.ErrCommandKeyConflict):
		return protocol.ErrKeyConflict
	case errors.Is(err, runs.ErrInvalidCancellationReason):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	default:
		return wireRunAccessError(err)
	}
}

func (s *handler) admitSteer(ctx context.Context, in protocol.SteerRunRequest, intent runs.CommandIdentity) error {
	if in.HistoryID == "" || in.Condition == "" {
		return protocol.ErrInvalidParams
	}
	runID, err := runParameter(in.RootRunID)
	if err != nil {
		return err
	}
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return err
	}
	current, err := s.Queries.RunDetail(ctx, runID, sessionID, in.HistoryID)
	if errors.Is(err, sessions.ErrHistoryChanged) {
		return protocol.ErrHistoryChanged
	}
	if err != nil {
		return wireRunAccessError(err)
	}
	if current.Lineage().IsChild() {
		return protocol.ErrInvalidParams
	}
	segment := current.ActiveSegmentID()
	if err := runs.RequireRunningSegment(current.Run, segment); err != nil {
		return wireSteerError(err)
	}
	control := s.RunStreams.ControlState(current.Run)
	if control.Stopping {
		return protocol.ErrRunStopping
	}
	if control.Recovering {
		return protocol.ErrConditionStale
	}
	if !matchesCondition(s.actions.steerAction(ctx, in.SessionKey, in.RootRunID, segment.String()), in.Condition) {
		return protocol.ErrConditionStale
	}
	input, err := s.decodeRunInput(ctx, in.Input)
	if err != nil {
		return err
	}
	_, err = s.Runs.Steer(ctx, runs.SteerCommand{RunID: runID, ExpectedSegmentID: segment, Input: input, Identity: intent})
	return wireSteerError(err)
}

func wireSteerError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, runs.ErrStaleSegment) {
		return protocol.ErrConditionStale
	}
	if errors.Is(err, runs.ErrRunStopping) {
		return protocol.ErrRunStopping
	}
	if errors.Is(err, runs.ErrCommandKeyConflict) {
		return protocol.ErrKeyConflict
	}
	if invalid := inputError(err); invalid != nil {
		return invalid
	}
	return wireLiveSegmentError(err)
}

const (
	sessionIDField = "sessionId"
	runIDField     = "runId"
)

func sessionParameter(text string) (identity.SessionID, error) {
	return wireIdentity(sessionIDField, text, identity.ParseSession)
}

func optionalSessionParameter(text string) (identity.SessionID, error) {
	return wireIdentity(sessionIDField, text, identity.ParseOptionalSession)
}

func runParameter(text string) (identity.RunID, error) {
	return wireIdentity(runIDField, text, identity.ParseRun)
}

func optionalRunParameter(text string) (identity.RunID, error) {
	return wireIdentity(runIDField, text, identity.ParseOptionalRun)
}

func wireIdentity[ID any](field, text string, parse func(string) (ID, error)) (ID, error) {
	id, err := parse(text)
	if err != nil {
		var zero ID
		return zero, protocol.NewFailure(protocol.ErrInvalidParams, fmt.Sprintf("%s: %v", field, err))
	}
	return id, nil
}

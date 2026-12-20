package delivery

import (
	"context"
	"errors"
	"fmt"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"

	"github.com/Tangerg/flame/sdk/go/identity"

	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) CancelRun(ctx context.Context, in protocol.CancelRunRequest) (*protocol.Cancellation, error) {
	command, err := s.cancellationCommand(ctx, in)
	if err != nil {
		return nil, err
	}
	result, err := s.runCancellations.Cancel(ctx, command)
	if err != nil {
		return nil, wireCancellationError(err)
	}
	return presentCancelResult(result), nil
}

func (s *Handler) cancellationCommand(ctx context.Context, in protocol.CancelRunRequest) (runs.CancelCommand, error) {
	id, err := runParameter(in.RunID)
	if err != nil {
		return runs.CancelCommand{}, err
	}
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return runs.CancelCommand{}, err
	}
	if in.HistoryID == "" || in.Condition == "" {
		return runs.CancelCommand{}, protocol.ErrInvalidParams
	}
	child := matchesCondition(s.views.cancelAction(ctx, in.SessionKey, in.RunID, true), in.Condition)
	if !child && !matchesCondition(s.views.cancelAction(ctx, in.SessionKey, in.RunID, false), in.Condition) {
		return runs.CancelCommand{}, protocol.ErrConditionStale
	}
	allowed := s.requestCanUseFeature(ctx, protocol.FeatureChildRuns)
	if child && !allowed {
		return runs.CancelCommand{}, wireRunAccessError(runs.ErrChildRunNotAllowed)
	}
	return runs.CancelCommand{RunID: id, Reason: in.Reason, AllowChildRun: allowed,
		Address: &runs.CancellationAddress{SessionID: sessionID, HistoryID: in.HistoryID, Child: child}}, nil
}

func wireCancellationError(err error) error {
	_, settlementFailed := errors.AsType[*runs.CancellationSettlementError](err)
	switch {
	case settlementFailed:
		return protocol.NewFailure(protocol.ErrInternalError, "cancellation settlement could not be confirmed", err)
	case errors.Is(err, runs.ErrCancellationTargetChanged):
		return protocol.ErrHistoryChanged
	case errors.Is(err, runs.ErrRunFinished):
		return protocol.ErrRunFinished
	case errors.Is(err, rundomain.ErrSessionBusy):
		return protocol.ErrSessionBusy
	case errors.Is(err, runs.ErrSegmentRecovering):
		return wireLiveSegmentError(err)
	case errors.Is(err, runs.ErrOriginalSourcePending):
		return wireOriginalSourcePending(err)
	case errors.Is(err, runs.ErrInvalidCancellationReason):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	default:
		return wireRunAccessError(err)
	}
}

func wireOriginalSourcePending(err error) protocol.Failure {
	return protocol.NewFailure(protocol.ErrPluginUnavailable, "the original tool source is temporarily unavailable", err)
}

func (s *Handler) SteerRun(ctx context.Context, in protocol.SteerRunRequest) (*protocol.Delivery, error) {
	if in.HistoryID == "" || in.Condition == "" {
		return nil, protocol.ErrInvalidParams
	}
	evidence, err := s.admitRunCommand(ctx, runs.CommandSteerInput, func(command *runs.CommandIdentity) error {
		return s.admitSteer(ctx, in, *command)
	})
	if err != nil {
		return nil, err
	}
	delivery, err := inputAdmission(evidence)
	if err != nil {
		return nil, err
	}
	return &delivery, nil
}

func (s *Handler) admitSteer(ctx context.Context, in protocol.SteerRunRequest, command runs.CommandIdentity) error {
	runID, err := runParameter(in.RootRunID)
	if err != nil {
		return err
	}
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return err
	}
	current, err := s.queries.RunDetail(ctx, s.runQuery(ctx, runID), sessionID, in.HistoryID)
	if errors.Is(err, sessions.ErrHistoryChanged) {
		return protocol.ErrHistoryChanged
	}
	if err != nil {
		return wireRunAccessError(err)
	}
	if current.Lineage().IsChild() {
		return protocol.ErrRunNotRoot
	}
	segment := current.ActiveSegmentID()
	if err := runs.RequireRunningSegment(current.Run, segment); err != nil {
		return wireSteerError(err)
	}
	control := s.runStreams.ControlState(current.Run)
	if control.Stopping {
		return protocol.ErrRunStopping
	}
	if control.Recovering {
		return protocol.ErrSessionBusy
	}
	if !matchesCondition(s.views.steerAction(ctx, in.SessionKey, in.RootRunID, segment.String()), in.Condition) {
		return protocol.ErrConditionStale
	}
	input, err := s.decodeRunInput(ctx, in.Input)
	if err != nil {
		return err
	}
	_, err = s.runs.Steer(ctx, runs.SteerCommand{RunID: runID, ExpectedSegmentID: segment, Input: input, Identity: command})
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
		return protocol.ErrIdempotencyConflict
	}
	if input, ok := errors.AsType[*runs.InputBlockError](err); ok {
		return invalidWireContentBlock(input.Index, wireContentField(input.Field), input.Detail)
	}
	if errors.Is(err, runs.ErrInputRequired) || errors.Is(err, runs.ErrUnsupportedMedia) {
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	}
	return wireLiveSegmentError(err)
}

const (
	sessionIDField = "sessionId"
	runIDField     = "runId"
	segmentIDField = "segmentId"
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

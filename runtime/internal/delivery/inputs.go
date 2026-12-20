package delivery

import (
	"context"
	"errors"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	InputsGet  Name = "inputs.get"
	InputsList Name = "inputs.list"
)

func registerInputs(registry *Registry) {
	registry.query(MethodMeta{Name: InputsGet, GoName: "GetInput", Errors: []string{
		protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(), protocol.ErrInputUnavailable.Error(),
	}}, func(service interface {
		GetInput(context.Context, protocol.GetInputRequest) (*protocol.InputRecord, error)
	}, ctx context.Context, in protocol.GetInputRequest) (*protocol.InputRecord, error) {
		return service.GetInput(ctx, in)
	})
	registry.query(MethodMeta{Name: InputsList, GoName: "ListInputs", Errors: []string{
		protocol.ErrSessionNotFound.Error(), protocol.ErrHistoryChanged.Error(),
	}}, func(service interface {
		ListInputs(context.Context, protocol.ListInputsRequest) (*protocol.Page[protocol.Delivery], error)
	}, ctx context.Context, in protocol.ListInputsRequest) (*protocol.Page[protocol.Delivery], error) {
		return service.ListInputs(ctx, in)
	})
}

func (s *Handler) GetInput(ctx context.Context, in protocol.GetInputRequest) (*protocol.InputRecord, error) {
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	itemID, err := wireIdentity("userItemId", in.UserItemID, identity.ParseItem)
	if err != nil {
		return nil, err
	}
	input, err := s.queries.Input(ctx, sessionID, in.HistoryID, itemID)
	if err != nil {
		return nil, wireHistoryError(err)
	}
	blocks, err := s.blocks(ctx, in.SessionKey, in.UserItemID, input.Blocks)
	if err != nil {
		return nil, err
	}
	return &protocol.InputRecord{Delivery: presentDelivery(input), Blocks: blocks}, nil
}

func (s *Handler) ListInputs(ctx context.Context, in protocol.ListInputsRequest) (*protocol.Page[protocol.Delivery], error) {
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	rootID, err := wireIdentity("rootRunId", in.RootRunID, identity.ParseOptionalRun)
	if err != nil {
		return nil, err
	}
	limit, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	page, err := s.queries.Inputs(ctx, sessions.InputQuery{SessionID: sessionID, HistoryID: in.HistoryID, RootRunID: rootID, Disposition: sessions.InputDisposition(in.Disposition)}, limit, in.Cursor)
	if err != nil {
		return nil, wireHistoryError(wirePageError(err))
	}
	return presentInputPage(page), nil
}

func presentInputPage(page pagination.Page[sessions.InputRecord]) *protocol.Page[protocol.Delivery] {
	result := make([]protocol.Delivery, len(page.Rows))
	for i, record := range page.Rows {
		result[i] = presentDelivery(record)
	}
	return protocol.NewPageWithCursor(result, page.NextCursor)
}

func wireHistoryError(err error) error {
	switch {
	case errors.Is(err, sessions.ErrInputUnavailable):
		return protocol.ErrInputUnavailable
	case errors.Is(err, sessions.ErrHistoryChanged):
		return protocol.ErrHistoryChanged
	default:
		return wireSessionErr(err)
	}
}

func presentDelivery(input sessions.InputRecord) protocol.Delivery {
	origin := protocol.DeliveryOrigin(input.Origin)
	if input.Origin == transcript.UserInputResume {
		origin = protocol.DeliveryResponse
	}
	delivery := protocol.Delivery{
		UserItemID: input.ItemID.String(), RootRunID: input.RootRunID.String(),
		Sequence: strconv.FormatInt(input.Sequence, 10), AcceptedAt: input.AcceptedAt, Origin: origin,
		Disposition: protocol.InputDisposition(input.Disposition()),
	}
	switch delivery.Disposition {
	case protocol.InputPending:
		delivery.Observation = protocol.ObservationPending
	case protocol.InputApplied:
		delivery.ResolvedAt = input.AppliedAt
		switch {
		case input.ResponseRecorded:
			delivery.Observation = protocol.ObservationIncluded
		case input.RootFinishedAt.IsZero():
			delivery.Observation = protocol.ObservationPending
		case input.DispatchRecorded:
			delivery.Observation = protocol.ObservationUnknown
		default:
			delivery.Observation = protocol.ObservationNotIncluded
		}
	case protocol.InputNotApplied:
		delivery.ResolvedAt = input.RootFinishedAt
		delivery.Reason = input.RejectionReason()
		delivery.Observation = protocol.ObservationNotIncluded
	}
	return delivery
}

// Admission is immutable. A later inputs.get may already report application,
// but that must not change what the original command acknowledged.
func inputAdmission(record operation.CommandEvidence) (protocol.Delivery, error) {
	if record.Removed {
		return protocol.Delivery{}, protocol.ErrInputUnavailable
	}
	if record.UserItemID == "" || record.InputSequence < 1 || record.InputAcceptedAt.IsZero() {
		return protocol.Delivery{}, operation.ErrOutcomeConflict
	}
	d := protocol.Delivery{UserItemID: record.UserItemID, RootRunID: record.RunID, Sequence: strconv.FormatInt(record.InputSequence, 10), AcceptedAt: record.InputAcceptedAt}
	switch runs.CommandOperation(record.RunOperation) {
	case runs.CommandSteerInput:
		d.Origin = protocol.DeliverySteer
		d.Disposition = protocol.InputPending
		d.Observation = protocol.ObservationPending
	case runs.CommandStartOpening:
		d.Origin = protocol.DeliveryOpening
		d.Disposition = protocol.InputApplied
		d.Observation = protocol.ObservationPending
		d.ResolvedAt = d.AcceptedAt
	case runs.CommandResumeOpening:
		d.Origin = protocol.DeliveryResponse
		d.Disposition = protocol.InputApplied
		d.Observation = protocol.ObservationPending
		d.ResolvedAt = d.AcceptedAt
	default:
		return protocol.Delivery{}, operation.ErrOutcomeConflict
	}
	return d, nil
}

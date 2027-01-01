package delivery

import (
	"context"
	"errors"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const InputsGet Name = "inputs.get"

func registerInputs(registry *Registry) {
	registry.query(MethodMeta{Name: InputsGet, GoName: "GetInput", Errors: []protocol.ProblemKind{
		protocol.ErrNotFound, protocol.ErrHistoryChanged, protocol.ErrInputUnavailable,
	}}, (*handler).GetInput)
}

func (h *handler) GetInput(ctx context.Context, in protocol.GetInputRequest) (*protocol.InputRecord, error) {
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	itemID, err := wireIdentity("userItemId", in.UserItemID, identity.ParseItem)
	if err != nil {
		return nil, err
	}
	input, err := h.Queries.Input(ctx, sessionID, in.HistoryID, itemID)
	if err != nil {
		return nil, wireHistoryError(err)
	}
	return h.presentInput(ctx, in.SessionKey, input)
}

func (h *handler) presentInput(ctx context.Context, key protocol.SessionKey, input sessions.InputRecord) (*protocol.InputRecord, error) {
	blocks, err := h.items().blocks(ctx, itemSource{SessionKey: key, ItemID: input.ItemID.String(), Field: inputAttachment}, input.Body.Content)
	if err != nil {
		return nil, err
	}
	return &protocol.InputRecord{Delivery: presentDelivery(input), Blocks: blocks}, nil
}

// wireHistoryError is for reading the history of a session.
func wireHistoryError(err error) error {
	switch {
	case errors.Is(err, sessions.ErrInputUnavailable):
		return protocol.ErrInputUnavailable
	case errors.Is(err, sessions.ErrHistoryChanged):
		return protocol.ErrHistoryChanged
	default:
		return wireSessionError(err)
	}
}

func presentDelivery(input sessions.InputRecord) protocol.Delivery {
	origin := protocol.DeliveryOrigin(input.Body.Origin)
	if input.Body.Origin == transcript.UserInputResume {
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
		case input.Evidence == sessions.InputIncluded:
			delivery.Observation = protocol.ObservationIncluded
		case input.AwaitingResponse():
			delivery.Observation = protocol.ObservationPending
		case input.Evidence == sessions.InputDispatched:
			delivery.Observation = protocol.ObservationUnknown
		default:
			delivery.Observation = protocol.ObservationNotIncluded
		}
	case protocol.InputNotApplied:
		delivery.ResolvedAt = input.RootUpdatedAt
		delivery.Reason = input.RejectionReason()
		delivery.Observation = protocol.ObservationNotIncluded
	}
	return delivery
}

// Admission is immutable. A later inputs.get may already report application,
// but that must not change what the original command acknowledged.
func inputAdmission(record operation.CommandEvidence) (*protocol.Delivery, error) {
	if record.UserItemID == "" || record.InputSequence < 1 || record.InputAcceptedAt.IsZero() {
		return nil, operation.ErrOutcomeConflict
	}
	d := &protocol.Delivery{UserItemID: record.UserItemID, RootRunID: record.RunID, Sequence: strconv.FormatInt(record.InputSequence, 10), AcceptedAt: record.InputAcceptedAt}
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
		return nil, operation.ErrOutcomeConflict
	}
	return d, nil
}

package delivery

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var modelEndpointKinds = wireVocabulary[modelref.EndpointKind, protocol.ModelEndpointKind]{
	{modelref.EndpointChat, protocol.ModelEndpointChat},
	{modelref.EndpointEmbedding, protocol.ModelEndpointEmbedding},
}

var modelInvocationStates = wireVocabulary[modelref.InvocationState, protocol.ModelInvocationState]{
	{modelref.InvocationStarted, protocol.ModelInvocationStarted},
	{modelref.InvocationCompleted, protocol.ModelInvocationCompleted},
	{modelref.InvocationFailed, protocol.ModelInvocationFailed},
	{modelref.InvocationUnknown, protocol.ModelInvocationUnknown},
}

var attemptStates = wireVocabulary[modelref.InvocationState, protocol.AttemptState]{
	{modelref.InvocationStarted, protocol.AttemptReserved},
	{modelref.InvocationCompleted, protocol.AttemptSucceeded},
	{modelref.InvocationFailed, protocol.AttemptFailed},
	{modelref.InvocationUnknown, protocol.AttemptUnknown},
}

func (s *Handler) ListAttempts(ctx context.Context, in protocol.ListAttemptsRequest) (*protocol.Page[protocol.Attempt], error) {
	if err := modelref.ValidateInvocationID(in.CallID); err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	if in.Cursor != "" {
		return nil, protocol.ErrCursorInvalid
	}
	row, found, err := s.queries.ModelAttempt(ctx, in.CallID, "")
	if err != nil {
		return nil, err
	}
	var values []protocol.Attempt
	if found && componentSession(ctx, row.Snapshot().Invocation.SessionID.String()) {
		attempt, err := s.presentAttempt(ctx, row)
		if err != nil {
			return nil, err
		}
		values = []protocol.Attempt{attempt}
	}
	return protocol.NewPageWithCursor(values, ""), nil
}

func (s *Handler) presentAttempt(ctx context.Context, observation modelref.EndpointObservation) (protocol.Attempt, error) {
	if err := observation.Validate(); err != nil {
		return protocol.Attempt{}, err
	}
	row := observation.Snapshot()
	call := row.Invocation
	actor := protocol.Actor{Kind: protocol.ActorRuntime, ID: string(call.Caller.Origin)}
	if call.Caller.Origin == extension.Human {
		actor = ownerActor()
	}
	// The journal admits a single physical dispatch per caller. A parent
	// identifies an enclosing operation, never another attempt of this call.
	value := protocol.Attempt{ID: call.ID, CallID: call.Caller.ID, Index: 1, Kind: modelEndpointKinds.mustWire(call.Kind()), Actual: protocol.SessionModel{Provider: call.Provider, Model: observation.ServedModel()}, Caller: actor, Endpoint: call.Provider, State: attemptStates.mustWire(row.State), StartedAt: call.StartedAt, EndedAt: row.FinishedAt, Usage: reportedUsage(observation.ReportedUsage())}
	if nano, priced := row.Cost.NanoUSD(); priced && value.Usage != nil {
		value.Pricing = protocol.PriceEstimated
		value.Usage.Cost = new(presentUSD(nano))
	}
	if row.Failure != "" {
		value.Problem = &protocol.FailureData{Code: "provider_failed", Message: "the provider call failed", Recovery: protocol.RecoverReview}
		if row.State == modelref.InvocationUnknown {
			value.Problem = &protocol.FailureData{Code: "dispatch_unknown", Message: "provider delivery could not be confirmed", Recovery: protocol.RecoverReview}
		}
	}
	if _, delegated := operation.ActorFrom(ctx); !delegated && call.Kind() == modelref.EndpointChat {
		var err error
		value.Request, err = s.attemptReference(ctx, observation, false)
		if err != nil {
			return protocol.Attempt{}, err
		}
		if observation.HasChatResponse() {
			value.Response, err = s.attemptReference(ctx, observation, true)
			if err != nil {
				return protocol.Attempt{}, err
			}
		}
	}
	return value, nil
}

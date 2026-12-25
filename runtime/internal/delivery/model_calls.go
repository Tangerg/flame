package delivery

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const ModelCallsGet Name = "modelCalls.get"

func registerModelCalls(registry *Registry) {
	registry.query(MethodMeta{Name: ModelCallsGet, GoName: "GetModelCall",
		Errors: []protocol.ProblemKind{protocol.ErrNotFound, protocol.ErrHistoryChanged}}, (*Handler).GetModelCall)
}

var modelCallKinds = wireVocabulary[modelcall.Kind, protocol.ModelCallKind]{
	{modelcall.Chat, protocol.ModelCallChat},
	{modelcall.Embedding, protocol.ModelCallEmbedding},
}

var modelCallStates = wireVocabulary[modelcall.State, protocol.ModelCallState]{
	{modelcall.Started, protocol.ModelCallStarted},
	{modelcall.Completed, protocol.ModelCallCompleted},
	{modelcall.Failed, protocol.ModelCallFailed},
	{modelcall.Unknown, protocol.ModelCallUnknown},
}

func (s *Handler) GetModelCall(ctx context.Context, in protocol.GetModelCallRequest) (*protocol.ModelCall, error) {
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	if in.HistoryID == "" {
		return nil, protocol.ErrInvalidParams
	}
	if err := modelcall.ValidateID(in.CallID); err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	call, found, err := s.queries.ModelCall(ctx, sessionID, in.HistoryID, in.CallID)
	if err != nil {
		return nil, wireItemScopeError(err)
	}
	if !found {
		return nil, protocol.ErrNotFound
	}
	return presentModelCall(ctx, in.SessionKey, call, s.exchangeReference)
}

func presentModelCall(ctx context.Context, key protocol.SessionKey, call sessions.ModelCall, reference exchangeReference) (*protocol.ModelCall, error) {
	out := &protocol.ModelCall{
		SessionKey: key, ID: call.ID, RunID: call.RunID.String(),
		Kind: modelCallKinds.mustWire(call.Kind), Use: protocol.ModelUse(call.Use), Origin: protocol.CallOrigin(call.Origin),
		Requested: presentSessionModel(call.Selection), Served: call.ServedModel,
		State: modelCallStates.mustWire(call.State), StartedAt: call.StartedAt, EndedAt: call.FinishedAt,
		Tokens: presentReportedTokens(call.Usage), Cost: presentCost(call.Cost),
	}
	if call.FirstOutput != nil {
		out.FirstOutputMS = new(call.FirstOutput.Milliseconds())
	}
	if _, delegated := operation.ActorFrom(ctx); delegated {
		return out, nil
	}
	out.Failure = call.Failure
	if call.Kind != modelcall.Chat {
		return out, nil
	}
	source := exchangeSource{SessionKey: key, CallID: call.ID}
	var err error
	if out.Request, err = referExchange(ctx, source, call.Exchange, reference); err != nil {
		return nil, err
	}
	if call.Exchange.Response.String() != "" {
		source.Response = true
		if out.Response, err = referExchange(ctx, source, call.Exchange, reference); err != nil {
			return nil, err
		}
	}
	return out, nil
}

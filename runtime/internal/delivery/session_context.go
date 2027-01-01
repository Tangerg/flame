package delivery

import (
	"context"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type sessionContexts interface {
	Measure(context.Context, identity.SessionID, flamemodel.Selection) (sessions.ContextEstimate, error)
}

var contextKinds = wireVocabulary[sessions.ContextKind, protocol.ContextKind]{
	{sessions.ContextInstructions, protocol.ContextInstructions},
	{sessions.ContextTools, protocol.ContextTools},
	{sessions.ContextState, protocol.ContextState},
	{sessions.ContextSummary, protocol.ContextSummary},
	{sessions.ContextReferences, protocol.ContextReferences},
	{sessions.ContextMessages, protocol.ContextMessages},
	{sessions.ContextReplies, protocol.ContextReplies},
	{sessions.ContextToolResults, protocol.ContextToolResults},
}

func (h *handler) GetSessionContext(ctx context.Context, in protocol.GetSessionRequest) (*protocol.SessionContext, error) {
	id, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	info, err := h.Sessions.Info(ctx, id)
	if err != nil {
		return nil, wireSessionError(err)
	}
	selection := info.Session.Defaults().EffectiveModel(h.Sessions.DefaultModelSelection())
	estimate, err := h.SessionContexts.Measure(ctx, id, selection)
	if err != nil {
		return nil, err
	}
	out := &protocol.SessionContext{
		SessionKey: protocol.SessionKey{SessionID: in.SessionID, HistoryID: info.HistoryID},
		Model:      presentSessionModel(selection), Parts: make([]protocol.ContextPart, len(estimate.Parts)),
	}
	for index, part := range estimate.Parts {
		out.Parts[index] = protocol.ContextPart{Kind: contextKinds.mustWire(part.Kind), Tokens: strconv.FormatInt(part.Tokens, 10)}
	}
	if estimate.Window > 0 {
		out.Window = strconv.FormatInt(estimate.Window, 10)
	}
	if estimate.CompactsAt > 0 {
		out.CompactsAt = strconv.FormatInt(estimate.CompactsAt, 10)
	}
	return out, nil
}

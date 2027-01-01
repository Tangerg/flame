package delivery

import (
	"context"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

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
	estimate, err := h.Queries.MeasureContext(ctx, id, h.Sessions.DefaultModelSelection())
	if err != nil {
		return nil, wireSessionError(err)
	}
	out := &protocol.SessionContext{
		SessionKey: protocol.SessionKey{SessionID: in.SessionID, HistoryID: estimate.HistoryID},
		Model:      presentSessionModel(estimate.Model), Parts: make([]protocol.ContextPart, len(estimate.Parts)),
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

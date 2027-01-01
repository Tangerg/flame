package sessions

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

// ContextKind tells apart what a request gives to its model.
type ContextKind string

const (
	ContextInstructions ContextKind = "instructions"
	ContextTools        ContextKind = "tools"
	ContextState        ContextKind = "state"
	ContextSummary      ContextKind = "summary"
	ContextReferences   ContextKind = "references"
	ContextMessages     ContextKind = "messages"
	ContextReplies      ContextKind = "replies"
	ContextToolResults  ContextKind = "toolResults"
)

type ContextPart struct {
	Kind   ContextKind
	Tokens int64
}

// ContextEstimate is what the next message of a Session sends to its model.
// A limit is zero while nothing is published about that model.
type ContextEstimate struct {
	Window     int64
	CompactsAt int64
	Parts      []ContextPart
}

type MeasuredContext struct {
	HistoryID string
	Model     flamemodel.Selection
	ContextEstimate
}

type conversationReader interface {
	View(context.Context, identity.SessionID) (conversation.View, error)
}

type contextEstimator interface {
	Measure(context.Context, flamemodel.Selection, conversation.View, *ModelCall) (ContextEstimate, error)
}

func (c *QueryCoordinator) MeasureContext(ctx context.Context, id identity.SessionID, fallback flamemodel.Selection) (MeasuredContext, error) {
	var result MeasuredContext
	var view conversation.View
	var last *ModelCall
	// A restore replaces both the conversation and its model calls. Resolve
	// the provider's limits only after releasing this history snapshot.
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		current, err := c.sessions.Get(ctx, id)
		if err != nil {
			return err
		}
		result.Model = current.Defaults().EffectiveModel(fallback)
		if result.HistoryID, err = c.sessions.HistoryID(ctx, id); err != nil {
			return err
		}
		if view, err = c.conversations.View(ctx, id); err != nil {
			return err
		}
		call, found, err := c.modelCalls.LastAnsweredInteraction(ctx, id)
		if found {
			last = &call
		}
		return err
	})
	if err != nil {
		return MeasuredContext{}, err
	}
	result.ContextEstimate, err = c.contexts.Measure(ctx, result.Model, view, last)
	return result, err
}

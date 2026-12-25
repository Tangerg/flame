package pluginservices

import (
	"context"
	"errors"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/core/chat"
	"github.com/samber/lo"
)

type conversationReader interface {
	Read(context.Context, identity.SessionID) ([]chat.Message, error)
}

func ConversationImplementation(conversations conversationReader) (frame.Implementation, error) {
	if lo.IsNil(conversations) {
		return frame.Implementation{}, errors.New("host conversation: conversation store is required")
	}
	return pluginsdk.ConversationImplementation(func(ctx context.Context, id identity.SessionID) (pluginsdk.Conversation, error) {
		messages, err := conversations.Read(ctx, id)
		if err != nil {
			return pluginsdk.Conversation{}, err
		}
		return pluginsdk.Conversation{Transcript: modeladapter.RenderTranscript(messages)}, nil
	})
}

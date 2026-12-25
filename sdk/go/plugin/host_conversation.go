package plugin

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

// Conversation is what the model has of a Session now, written out as text. A
// compaction leaves its summary in place of the messages it covers, and a
// rollback can leave nothing.
type Conversation struct {
	Transcript string `json:"transcript"`
}

type ConversationRequest struct {
	SessionID string `json:"sessionId"`
}

var conversationMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[ConversationRequest, Conversation], frame.MethodConfig{
	Name: "flame.session/read-conversation.v1", Kind: frame.Query, Target: extension.ScopeCall,
	Description: "Read what the model has of a Session's conversation, written out as text and shortened to fit one model request.",
})

func ConversationMethod() (frame.TypedMethod[ConversationRequest, Conversation], error) {
	return conversationMethod()
}

func ReadConversation(ctx context.Context, host frame.Service, sessionID string) (Conversation, error) {
	method, err := ConversationMethod()
	if err != nil {
		return Conversation{}, err
	}
	return method.Query(ctx, host, ConversationRequest{SessionID: sessionID})
}

func ConversationImplementation(read func(context.Context, identity.SessionID) (Conversation, error)) (frame.Implementation, error) {
	if read == nil {
		return frame.Implementation{}, errors.New("host conversation: conversation owner is required")
	}
	method, err := ConversationMethod()
	if err != nil {
		return frame.Implementation{}, err
	}
	return method.ImplementQuery(func(ctx context.Context, request ConversationRequest) (Conversation, error) {
		id, err := identity.ParseSession(request.SessionID)
		if err != nil {
			return Conversation{}, &frame.Refusal{Code: InvalidInputCode, Message: err.Error()}
		}
		return read(ctx, id)
	})
}

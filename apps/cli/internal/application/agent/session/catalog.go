package session

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type Catalog interface {
	ListSessions(context.Context, conversation.SessionQuery) (conversation.SessionPage, error)
	CreateSession(context.Context, string) (protocol.Session, error)
	UpdateSession(context.Context, conversation.UpdateSession) (protocol.Session, error)
	SetSessionDefaults(context.Context, protocol.SetSessionDefaultsRequest) (protocol.SessionDefaults, error)
	SetFavorite(context.Context, protocol.SetFavoriteRequest) (protocol.Preferences, error)
	AcknowledgeEffects(context.Context, conversation.Session) error
	DeleteSession(context.Context, conversation.DeleteSession) error
	SettleDeletion(context.Context, string) (bool, error)
}

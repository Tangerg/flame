package session

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type runtime interface {
	CreateSession(context.Context, string) (conversation.Session, error)
	GetSession(context.Context, string) (conversation.View, error)
}

func Open(ctx context.Context, rt runtime, id, workspace string) (conversation.View, error) {
	if id != "" {
		snapshot, err := rt.GetSession(ctx, id)
		if err != nil {
			return conversation.View{}, fmt.Errorf("could not open the session %s: %w", id, err)
		}
		return snapshot, nil
	}

	created, err := rt.CreateSession(ctx, workspace)
	if err != nil {
		return conversation.View{}, fmt.Errorf("could not start a session: %w", err)
	}
	return created.EmptyView(), nil
}

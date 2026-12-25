package session

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

type runtime interface {
	CreateSession(context.Context, string) (conversation.Session, error)
	GetSession(context.Context, string) (conversation.SessionSnapshot, error)
}

func Open(ctx context.Context, rt runtime, id, workspace string) (conversation.SessionSnapshot, error) {
	if id != "" {
		snapshot, err := rt.GetSession(ctx, id)
		if err == nil {
			err = snapshot.Validate()
		}
		if err != nil {
			return conversation.SessionSnapshot{}, fmt.Errorf("could not open the session %s: %w", id, err)
		}
		return snapshot, nil
	}

	created, err := rt.CreateSession(ctx, workspace)
	snapshot := conversation.SessionSnapshot{Session: created}
	if err == nil {
		err = snapshot.Validate()
	}
	if err != nil {
		return conversation.SessionSnapshot{}, fmt.Errorf("could not start a session: %w", err)
	}
	return snapshot, nil
}

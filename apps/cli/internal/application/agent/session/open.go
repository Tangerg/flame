package session

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type runtime interface {
	CreateSession(context.Context, string) (protocol.Session, error)
	ObserveSession(context.Context, string) (conversation.Observation, error)
}

func Open(ctx context.Context, rt runtime, id, workspace string) (conversation.Observation, error) {
	if id == "" {
		created, err := rt.CreateSession(ctx, workspace)
		if err != nil {
			return conversation.Observation{}, fmt.Errorf("could not start a session: %w", err)
		}
		id = created.ID
	}
	observed, err := rt.ObserveSession(ctx, id)
	if err != nil {
		return conversation.Observation{}, fmt.Errorf("could not open the session %s: %w", id, err)
	}
	return observed, nil
}

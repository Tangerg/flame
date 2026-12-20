package goals

import (
	"context"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
)

type Store interface {
	Slot(context.Context, identity.SessionID) (goal.Slot, error)
	Get(ctx context.Context, sessionID identity.SessionID) (goal.Current, error)
	Save(ctx context.Context, replacement goal.Replacement) (applied bool, err error)
	ClearIf(ctx context.Context, sessionID identity.SessionID, expected goal.Version, cause goal.EndCause, at time.Time) (applied bool, err error)
	List(ctx context.Context) ([]goal.Goal, error)
}

func loadGoal(ctx context.Context, store Store, sessionID identity.SessionID) (goal.Goal, bool, error) {
	current, err := store.Get(ctx, sessionID)
	if err != nil {
		return goal.Goal{}, false, err
	}
	value, exists := current.Goal()
	return value, exists, nil
}

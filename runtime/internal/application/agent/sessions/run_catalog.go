package sessions

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type runReader interface {
	ListRuns(ctx context.Context, sessionID identity.SessionID) ([]run.Run, error)
}

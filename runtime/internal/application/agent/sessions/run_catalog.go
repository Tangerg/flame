package sessions

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type runReader interface {
	ActiveRoot(context.Context, identity.SessionID) (*runs.ActiveRoot, error)
	RollbackSuffix(ctx context.Context, sessionID identity.SessionID, through identity.RunID) (keepMessages int, drop []identity.RunID, err error)
}

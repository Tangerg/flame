package sessions

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type runReader interface {
	ActiveRoot(context.Context, identity.SessionID) (*runs.ActiveRoot, error)
	// ListRuns returns admission order, with each tree together and parents first.
	ListRuns(ctx context.Context, sessionID identity.SessionID) ([]run.Run, error)
}

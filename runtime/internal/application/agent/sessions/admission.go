package sessions

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// A successful acquisition returns the gate's idempotent release function.
type Admissions interface {
	AcquireSession(ctx context.Context, sessionID identity.SessionID) (release func(), ok bool, err error)
	AcquireWorkspaceRollback(ctx context.Context, sessionID identity.SessionID) (release func(), ok bool, err error)
	AcquireWorkingTreeMutation(cwd string) (release func(), ok bool, err error)
	AcquireWorkspaceBinding(cwd string) (release func(), ok bool, err error)
}

func (c *Coordinator) claimSessionMutation(ctx context.Context, sessionID identity.SessionID) (func(), error) {
	release, acquired, err := c.admissions.AcquireSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, run.ErrSessionBusy
	}
	return release, nil
}

func (c *Coordinator) ClaimIdleSession(ctx context.Context, sessionID identity.SessionID) (func(), error) {
	release, err := c.claimSessionMutation(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	active, err := c.runs.ActiveRoot(ctx, sessionID)
	if err != nil {
		release()
		return nil, err
	}
	if active != nil {
		release()
		return nil, run.ErrSessionBusy
	}
	return release, nil
}

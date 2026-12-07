package sessions

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/identity"

	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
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
		return nil, rundomain.ErrSessionBusy
	}
	return release, nil
}

func (c *Coordinator) claimIdleSession(ctx context.Context, sessionID identity.SessionID) (func(), error) {
	release, err := c.claimSessionMutation(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	open, err := c.interrupts.List(ctx, sessionID)
	if err != nil {
		release()
		return nil, err
	}
	if len(open) > 0 {
		release()
		return nil, rundomain.ErrSessionBusy
	}
	return release, nil
}

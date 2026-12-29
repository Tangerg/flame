package pluginservices

import (
	"context"
	"errors"

	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

// GenerateSessionTitle proposes nothing while no provider of titles is active.
func (c *CommandCalls) GenerateSessionTitle(ctx context.Context, sessionID identity.SessionID, opening string) (_ string, returned error) {
	contract, err := pluginsdk.SessionTitleContract()
	if err != nil {
		return "", err
	}
	method, err := pluginsdk.SessionTitleMethod()
	if err != nil {
		return "", err
	}
	resolved, err := c.role(ctx, contract)
	if err != nil || resolved.Availability != plugin.Available {
		return "", err
	}
	source, borrowed, err := c.open(ctx, resolved)
	if err != nil {
		return "", err
	}
	defer func() { returned = errors.Join(returned, borrowed.Close()) }()
	if operation.Identity(ctx) == "" {
		ctx = operation.Bind(ctx, "sessions.generateTitle", "")
	}
	invocation, err := operation.Capture(ctx, framecall.Target{Scope: string(extension.ComponentScopeSession), Reference: sessionID.String()})
	if err != nil {
		return "", err
	}
	ctx, err = framecall.WithInvocation(ctx, invocation)
	if err != nil {
		return "", err
	}
	if text := []rune(opening); len(text) > pluginsdk.SessionTitleOpeningRunes {
		opening = string(text[:pluginsdk.SessionTitleOpeningRunes])
	}
	return backendadapter.Invoke(ctx, borrowed, source.Contribution, method, opening)
}

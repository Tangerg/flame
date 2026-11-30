package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/identity"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/packages/go-sdk/scopewire"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	framecall "github.com/Tangerg/frame/call"
	"github.com/Tangerg/scope/core/chat"
)

func (c *CommandCalls) GenerateSessionTitle(ctx context.Context, sessionID identity.SessionID, opening string, utility modeladapter.AuxiliaryResolver) (_ string, returned error) {
	contract, err := pluginsdk.SessionTitleContract()
	if err != nil {
		return "", err
	}
	location, borrowed, err := contributionSession(ctx, c.framework, c.installations, c.selections, c.pool, contract)
	if errors.Is(err, errInactive) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { returned = errors.Join(returned, borrowed.Close()) }()
	ctx = borrowed.Context()
	if operation.Identity(ctx) == "" {
		ctx = operation.Bind(ctx, "sessions.generateTitle", "")
	}
	invocation, err := operation.Capture(ctx, framecall.Target{Scope: string(extension.ComponentScopeSession), Reference: sessionID.String()})
	if err != nil {
		return "", err
	}
	ctx, err = pluginmcp.WithInvocation(ctx, invocation)
	if err != nil {
		return "", err
	}

	budget := modeladapter.AuxiliaryBudget{MaxInputBytes: pluginsdk.SessionTitleModelBytes, MaxOutputTokens: pluginsdk.SessionTitleModelTokens}
	policy := auxiliaryTextRequest{maxInputBytes: budget.MaxInputBytes, maxOutputTokens: budget.MaxOutputTokens}
	admission := newExternalCallLedger("session title", 1)
	callback, err := pluginsdk.NewModelCallback(func(ctx context.Context, command pluginmcp.Command[scopewire.Request]) (_ *chat.Response, returned error) {
		request := chat.Request(command.Input)
		if !policy.admits(request) {
			return nil, &framecall.Refusal{Code: refusalModelEnvelope, Message: "session title: model envelope refused"}
		}
		input, err := command.RequestInput()
		if err != nil {
			return nil, err
		}
		if err := admission.admit(string(command.ID), externalModelCall, input); err != nil {
			return nil, err
		}
		selected, release, err := utility(ctx, budget)
		if err != nil {
			return nil, err
		}
		defer func() { returned = errors.Join(returned, release()) }()
		return selected.Model().Call(ctx, &request)
	})
	if err != nil {
		return "", err
	}
	session := borrowed.Session()
	metadata, revoke, err := c.pool.OpenCallbacks(ctx, location.ServerID, session, mcp.CallbackPayloadBytes, callback)
	if err != nil {
		return "", err
	}
	defer revoke()

	exported, err := pluginmcp.ResolveCapability(ctx, session, location.Export, contract)
	if err != nil {
		return "", err
	}
	method, err := pluginsdk.SessionTitleMethod()
	if err != nil {
		return "", err
	}
	bound, err := method.Bind(exported)
	if err != nil {
		return "", err
	}
	if text := []rune(opening); len(text) > pluginsdk.SessionTitleOpeningRunes {
		opening = string(text[:pluginsdk.SessionTitleOpeningRunes])
	}
	return bound.CallWithMetadata(ctx, opening, metadata)
}

package pluginservices

import (
	"context"
	"errors"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
)

func (c *CommandCalls) GenerateSessionTitle(ctx context.Context, sessionID identity.SessionID, opening string, utility modeladapter.AuxiliaryResolver) (_ string, returned error) {
	contract, err := pluginsdk.SessionTitleContract()
	if err != nil {
		return "", err
	}
	method, err := pluginsdk.SessionTitleMethod()
	if err != nil {
		return "", err
	}
	location, borrowed, err := contributionSession(ctx, c.framework, c.installations, c.selections, c.backends, contract)
	if errors.Is(err, errInactive) {
		return "", nil
	}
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

	budget := modeladapter.AuxiliaryBudget{MaxInputBytes: pluginsdk.SessionTitleModelBytes, MaxOutputTokens: pluginsdk.SessionTitleModelTokens}
	model := utility.Model(budget)
	admission := newExternalCallLedger("session title", 1)
	completion, err := pluginsdk.ModelCallImplementation(func(ctx context.Context, id string, request chat.Request) (*chat.Response, error) {
		if !admitsAuxiliaryText(request, budget) {
			return nil, &frame.Refusal{Code: refusalModelEnvelope, Message: "session title: model envelope refused"}
		}
		input, err := framevalue.EncodeJSON(request)
		if err != nil {
			return nil, err
		}
		if err := admission.admit(id, externalModelCall, input); err != nil {
			return nil, err
		}
		return model.Call(ctx, request.Clone())
	})
	if err != nil {
		return "", err
	}
	if text := []rune(opening); len(text) > pluginsdk.SessionTitleOpeningRunes {
		opening = string(text[:pluginsdk.SessionTitleOpeningRunes])
	}
	var title string
	err = borrowed.Call(ctx, location.ContributionID.String(), func(ctx context.Context, service frame.Service) error {
		var err error
		title, err = method.Query(ctx, service, opening)
		return err
	}, completion)
	return title, err
}

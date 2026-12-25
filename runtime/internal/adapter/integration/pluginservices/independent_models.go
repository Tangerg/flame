package pluginservices

import (
	"context"
	"errors"
	"fmt"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
	"github.com/samber/lo"
	"go.opentelemetry.io/otel/trace"
)

type modelRole interface {
	Read(context.Context) (modelref.RoleSetting, error)
}

type chatModels interface {
	ResolveChat(context.Context, flamemodel.Use, flamemodel.Selection) (modeladapter.ResolvedChat, error)
}

// IndependentModels performs the model exchanges no conversation makes: a
// plugin's own and Runtime's utility work. Both pass the router, the input
// transforms, the observers and the admission a conversation's calls pass.
type IndependentModels struct {
	composition *CallComposition
	chats       chatModels
	utility     modelRole
	fallback    flamemodel.Selection
}

// NewIndependentModels answers utility work with the fallback while the user
// has chosen no model for it.
func NewIndependentModels(composition *CallComposition, chats chatModels, utility modelRole, fallback flamemodel.Selection) (*IndependentModels, error) {
	if composition == nil || lo.IsNil(chats) || lo.IsNil(utility) {
		return nil, errors.New("independent models: call composition, chat resolver and utility role are required")
	}
	if err := fallback.ValidateExact(); err != nil {
		return nil, fmt.Errorf("independent models: default selection: %w", err)
	}
	return &IndependentModels{composition: composition, chats: chats, utility: utility, fallback: fallback}, nil
}

// Utility is the model of Runtime's own background work.
func (m *IndependentModels) Utility() chat.Model {
	return chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		ctx, err := framecall.WithInvocation(ctx, derivedInvocation(ctx))
		if err != nil {
			return nil, err
		}
		return m.utilityExchange(ctx, request)
	})
}

// Implementation serves every backend's own model calls.
func (m *IndependentModels) Implementation() (frame.Implementation, error) {
	return pluginsdk.GenerateImplementation(func(ctx context.Context, input pluginsdk.GenerateRequest) (*chat.Response, error) {
		if input.Selection == nil {
			return m.utilityExchange(ctx, &input.Request)
		}
		named, err := flamemodel.NewWithReasoningEffort(input.Selection.Provider, input.Selection.Model, input.Selection.ReasoningEffort)
		if err != nil {
			return nil, err
		}
		return m.exchange(ctx, flamemodel.Independent, named, &input.Request)
	})
}

func (m *IndependentModels) utilityExchange(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	role, err := m.utility.Read(ctx)
	if err != nil {
		return nil, fmt.Errorf("utility model: read the user's choice: %w", err)
	}
	selection := role.Selection
	if !selection.Configured() {
		selection = m.fallback
	}
	return m.exchange(ctx, flamemodel.Utility, selection, request)
}

func (m *IndependentModels) exchange(ctx context.Context, use flamemodel.Use, proposed flamemodel.Selection, request *chat.Request) (_ *chat.Response, returned error) {
	selection, err := m.composition.SelectModel(ctx, models.SelectionInput{Use: use, Proposed: proposed, Request: request})
	if err != nil {
		return nil, fmt.Errorf("%s model: select route: %w", use, err)
	}
	trace.SpanFromContext(ctx).SetAttributes(
		telemetry.ProviderIDKey.String(selection.Provider()),
		telemetry.ModelKey.String(selection.Model()),
	)
	resolved, err := m.chats.ResolveChat(ctx, use, selection)
	if err != nil {
		return nil, fmt.Errorf("%s model: resolve %s/%s: %w", use, selection.Provider(), selection.Model(), err)
	}
	defer func() { returned = errors.Join(returned, resolved.Close(ctx)) }()
	selected, err := modeladapter.NewSelectedChat(selection, resolved)
	if err != nil {
		return nil, err
	}
	return m.composition.exchange(ctx, selected, request)
}

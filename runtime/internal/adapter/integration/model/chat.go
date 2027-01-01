package model

import (
	"context"
	"errors"
	"fmt"
	"iter"

	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
	"github.com/samber/lo"
)

// ChatModels are the chat models of the installed providers.
type ChatModels interface {
	// ResolveChat reads what is published about a model. Whether its provider can
	// be reached is up to each call.
	ResolveChat(context.Context, flamemodel.Selection) (Chat, error)
	// Pending names the plugin that a call would have to wait for.
	Pending(context.Context, flamemodel.Selection) error
}

// A provider counter borrows the request for the duration of the call.
type InputTokenCounter func(context.Context, *chat.Request) (int64, error)

type ChatConfig struct {
	Selection flamemodel.Selection
	Provider  models.ProviderProfile
	Streamer  chat.Streamer
	// Counter is nil for a provider that cannot count the tokens of a request.
	Counter InputTokenCounter
}

// Chat is a selected model with what its provider publishes about it.
type Chat struct {
	config ChatConfig
	limits modelref.TokenLimits
}

func NewChat(config ChatConfig) (Chat, error) {
	if err := config.Selection.ValidateExact(); err != nil {
		return Chat{}, err
	}
	if lo.IsNil(config.Streamer) {
		return Chat{}, errors.New("model: a chat model requires its streamer")
	}
	if config.Provider.ID != config.Selection.Provider() {
		return Chat{}, fmt.Errorf("model: %s cannot use the profile of %q", config.Selection, config.Provider.ID)
	}
	if err := models.AdmitChat(config.Selection, config.Provider.Profile); err != nil {
		return Chat{}, SelectionFailure(config.Selection, err)
	}
	facts, _ := config.Provider.Model(config.Selection.Model())
	limits, err := modelref.NewTokenLimits(facts.Limits.ContextWindow, facts.Limits.MaxInputTokens, facts.Limits.MaxOutputTokens)
	if err != nil {
		return Chat{}, err
	}
	return Chat{config: config, limits: limits}, nil
}

// SelectionFailure is how a call fails that found no way to its model. A cause
// that is about neither the model nor its provider stays as it is.
func SelectionFailure(selection flamemodel.Selection, cause error) error {
	refused := &models.SelectionError{Selection: selection, Cause: cause}
	if refused.Reason() == "" {
		return cause
	}
	return &run.FailureError{Kind: run.FailureModelUnavailable, Err: refused}
}

func (c Chat) Source() plugin.ContributionSource { return c.config.Provider.Implementation.Source }
func (c Chat) Selection() flamemodel.Selection   { return c.config.Selection }
func (c Chat) TokenLimits() modelref.TokenLimits { return c.limits }

// Streamer sends a request in the form that the model can read.
func (c Chat) Streamer() chat.Streamer {
	return chat.StreamerFunc(func(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
		return c.config.Streamer.Stream(ctx, c.readable(request))
	})
}

// Counter counts what Streamer sends.
func (c Chat) Counter() InputTokenCounter {
	if c.config.Counter == nil {
		return nil
	}
	return func(ctx context.Context, request *chat.Request) (int64, error) {
		return c.config.Counter(ctx, c.readable(request))
	}
}

func (c Chat) readable(request *chat.Request) *chat.Request {
	readable := *request
	readable.Messages = models.ReadableResults(c.config.Selection, c.config.Provider.Profile, request.Messages)
	return &readable
}

// PrepareRequest gives a request of its own to the model as it is selected.
func (c Chat) PrepareRequest(request *chat.Request) (*chat.Request, error) {
	if request == nil {
		return nil, errors.New("model: request is required")
	}
	if err := request.Validate(); err != nil {
		return nil, err
	}
	effort := chat.ReasoningEffort(c.config.Selection.ReasoningEffort())
	if request.Options.ReasoningEffort != "" && request.Options.ReasoningEffort != effort {
		return nil, errors.New("model: request cannot replace selected reasoning effort")
	}
	prepared := request.Clone()
	prepared.Options.ReasoningEffort = effort
	return prepared, nil
}

func (c Chat) AdmitInput(request *chat.Request) error {
	if request == nil {
		return errors.New("model: final request is required")
	}
	if err := request.Validate(); err != nil {
		return err
	}
	if request.Options.Model != "" && request.Options.Model != c.config.Selection.Model() {
		return errors.New("model: request cannot replace selected model")
	}
	if err := models.AdmitContent(c.config.Selection, c.config.Provider.Profile, request.Messages); err != nil {
		return SelectionFailure(c.config.Selection, err)
	}
	return nil
}

func (c Chat) AdmitRequest(ctx context.Context, request *chat.Request) error {
	if err := c.AdmitInput(request); err != nil {
		return &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
	}
	budget, err := c.limits.Budget(request.Options.MaxOutputTokens)
	if err != nil || !budget.Bounded() {
		return err
	}
	count, err := c.measureInput(ctx, request)
	if err != nil {
		return err
	}
	if err := budget.Admit(count); err != nil {
		return &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: err}
	}
	return nil
}

func (c Chat) measureInput(ctx context.Context, request *chat.Request) (int64, error) {
	if counter := c.Counter(); counter != nil {
		count, err := counter(ctx, request)
		if err != nil {
			return 0, fmt.Errorf("model: count provider input: %w", err)
		}
		return count, nil
	}
	estimate, err := flamemodel.EstimateRequestTokens(request)
	if err != nil {
		return 0, fmt.Errorf("model: estimate provider input: %w", err)
	}
	return int64(estimate), nil
}

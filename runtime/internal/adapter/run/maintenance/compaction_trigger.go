package maintenance

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
	corecontent "github.com/Tangerg/scope/core/content"
)

type modelContextBudget struct {
	maxTokens  int
	prefix     *chat.Request
	tail       []chat.Message
	adjustment int
	counter    modelContextInputTokenCounter
}

type modelContextInputTokenCounter interface {
	CountInputTokens(context.Context, *chat.Request) (int64, error)
}

type modelContextFootprint struct {
	tokens           int
	estimatedTokens  int
	providerMeasured bool
}

func (m modelContextFootprint) budgetTokens(adjustment int) int {
	if m.providerMeasured {
		return m.tokens
	}
	return calibratedTokenEstimate(m.tokens, adjustment)
}

func newModelContextBudget(
	maxTokens int,
	prefix *chat.Request,
	tail []chat.Message,
	adjustment int,
	counter modelContextInputTokenCounter,
) modelContextBudget {
	return modelContextBudget{
		maxTokens:  maxTokens,
		prefix:     prefix,
		tail:       cloneMessages(tail),
		adjustment: adjustment,
		counter:    counter,
	}
}

func (m modelContextBudget) triggered(ctx context.Context, messages []chat.Message) (bool, int, error) {
	footprint, err := m.triggerFootprint(ctx, messages)
	if err != nil {
		return false, 0, err
	}
	return footprint.budgetTokens(m.adjustment) >= m.maxTokens, footprint.estimatedTokens, nil
}

func (m modelContextBudget) exceeded(ctx context.Context, messages []chat.Message) (bool, int, error) {
	footprint, err := m.replacementFootprint(ctx, messages)
	if err != nil {
		return false, 0, err
	}
	return footprint.budgetTokens(m.adjustment) >= m.maxTokens, footprint.estimatedTokens, nil
}

func (m modelContextBudget) triggerFootprint(ctx context.Context, messages []chat.Message) (modelContextFootprint, error) {
	tokens, err := m.estimatedTokens(messages)
	if err != nil {
		return modelContextFootprint{}, err
	}
	calibrated := calibratedTokenEstimate(tokens, m.adjustment)
	if m.counter == nil || (calibrated < m.maxTokens && !m.hasProviderPricedMedia(messages)) {
		return modelContextFootprint{tokens: tokens, estimatedTokens: tokens}, nil
	}
	return m.countInputTokens(ctx, messages, tokens)
}

func (m modelContextBudget) replacementFootprint(ctx context.Context, messages []chat.Message) (modelContextFootprint, error) {
	tokens, err := m.estimatedTokens(messages)
	if err != nil {
		return modelContextFootprint{}, err
	}
	if m.counter != nil {
		return m.countInputTokens(ctx, messages, tokens)
	}
	return modelContextFootprint{tokens: tokens, estimatedTokens: tokens}, nil
}

func (m modelContextBudget) countInputTokens(
	ctx context.Context,
	messages []chat.Message,
	estimatedTokens int,
) (modelContextFootprint, error) {
	count, err := m.counter.CountInputTokens(ctx, m.request(messages).Clone())
	if err != nil {
		return modelContextFootprint{}, fmt.Errorf("maintenance: count provider input tokens: %w", err)
	}
	return modelContextFootprint{
		tokens:           tokenLimitInt(count),
		estimatedTokens:  estimatedTokens,
		providerMeasured: true,
	}, nil
}

func (m modelContextBudget) hasProviderPricedMedia(messages []chat.Message) bool {
	for _, group := range [][]chat.Message{m.prefix.Messages, messages, m.tail} {
		for messageIndex := range group {
			for partIndex := range group[messageIndex].Parts {
				part := group[messageIndex].Parts[partIndex]
				if part.Kind == chat.PartMedia {
					return true
				}
				if part.ToolResult != nil {
					for _, content := range part.ToolResult.Output.Content {
						if content.Kind == corecontent.Media {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

func (m modelContextBudget) request(messages []chat.Message) *chat.Request {
	request := *m.prefix
	request.Messages = slices.Concat(m.prefix.Messages, messages, m.tail)
	return &request
}

func (m modelContextBudget) estimatedTokens(messages []chat.Message) (int, error) {
	request := m.request(messages)
	if len(request.Messages) == 0 {
		return 0, nil
	}
	tokens, err := model.EstimateRequestTokens(request)
	if err != nil {
		return 0, fmt.Errorf("maintenance: estimate model context: %w", err)
	}
	return tokens, nil
}

func calibratedTokenEstimate(estimate, adjustment int) int {
	if adjustment > 0 && estimate > math.MaxInt-adjustment {
		return math.MaxInt
	}
	if adjustment < 0 && estimate < -adjustment {
		return 0
	}
	return estimate + adjustment
}

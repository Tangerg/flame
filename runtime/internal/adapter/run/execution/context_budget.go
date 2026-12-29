package execution

import (
	"context"
	"fmt"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/content"
)

type contextBudget struct {
	modelref.InputBudget
	counter modeladapter.InputTokenCounter
}

func (b contextBudget) measure(ctx context.Context, request *chat.Request) (int64, error) {
	estimate, err := flamemodel.EstimateRequestTokens(request)
	if err != nil {
		return 0, fmt.Errorf("execution: estimate context: %w", err)
	}
	if b.counter == nil || !b.NeedsCompaction(int64(estimate)) && !hasMedia(request.Messages) {
		return int64(estimate), nil
	}
	tokens, err := b.counter(ctx, request)
	if err != nil {
		return 0, fmt.Errorf("execution: count provider input tokens: %w", err)
	}
	return tokens, nil
}

func hasMedia(messages []chat.Message) bool {
	for _, message := range messages {
		for _, part := range message.Parts {
			if part.Kind == chat.PartMedia {
				return true
			}
			if result := part.ToolResult; result != nil {
				for _, block := range result.Output.Content {
					if block.Kind == content.Media {
						return true
					}
				}
			}
		}
	}
	return false
}

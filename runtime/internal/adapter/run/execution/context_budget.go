package execution

import (
	"context"
	"fmt"
	"math"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/content"
)

// An input estimate is calibrated against the last call by the same process.
// Provider measurements already price the entire request, including media.
type contextBudget struct {
	modelref.InputBudget
	counter    modeladapter.InputTokenCounter
	adjustment int64
}

func (b contextBudget) measure(ctx context.Context, request *chat.Request) (estimate int, tokens int64, err error) {
	estimate, err = model.EstimateRequestTokens(request)
	if err != nil {
		return 0, 0, fmt.Errorf("execution: estimate context: %w", err)
	}
	tokens = int64(estimate)
	if b.adjustment > math.MaxInt64-tokens {
		tokens = math.MaxInt64
	} else {
		tokens = max(0, tokens+b.adjustment)
	}
	if b.counter != nil && (b.NeedsCompaction(tokens) || hasMedia(request.Messages)) {
		tokens, err = b.counter(ctx, request)
		if err != nil {
			return 0, 0, fmt.Errorf("execution: count provider input tokens: %w", err)
		}
	}
	return estimate, tokens, nil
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

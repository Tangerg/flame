package maintenance

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/identity"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	executionadapter "github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/scope/core/chat"
)

var (
	errModelContextCannotFit        = errors.New("maintenance: protected model context cannot fit")
	errModelContextCompactionVetoed = errors.New("maintenance: required model context compaction was vetoed")
)

func (c *Compactor) durableHistory(ctx context.Context, request executionadapter.ModelContextCompaction) ([]chat.Message, []chat.Message, int, error) {
	candidate := request.Candidate()
	stored, err := c.store.Read(ctx, request.SessionID())
	if err != nil {
		return nil, nil, 0, fmt.Errorf("maintenance: read model context: %w", err)
	}
	ephemeralStart, err := request.EphemeralSuffixStart(stored)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("maintenance: candidate_messages=%d durable_messages=%d: %w",
			len(candidate), len(stored), err)
	}
	ephemeral := candidate[ephemeralStart:]
	protectedTail := max(request.ProtectedTail()-len(ephemeral), 0)
	if protectedTail > len(stored) {
		return nil, nil, 0, fmt.Errorf("%w: protected durable tail %d exceeds stored history %d",
			executionadapter.ErrModelContextDiverged, protectedTail, len(stored))
	}
	return stored, ephemeral, protectedTail, nil
}

func (c *Compactor) CompactModelContext(
	ctx context.Context,
	request executionadapter.ModelContextCompaction,
) (executionadapter.ModelContextCompactionResult, error) {
	candidate := request.Candidate()
	history, ephemeral, protectedTail := candidate, []chat.Message(nil), request.ProtectedTail()
	if request.Durable() {
		var err error
		history, ephemeral, protectedTail, err = c.durableHistory(ctx, request)
		if err != nil {
			return executionadapter.ModelContextCompactionResult{}, err
		}
	}

	limits := request.TokenLimits()
	prefix := request.Prefix()
	trigger, err := c.policy.tokenTrigger(limits, prefix.Options)
	if err != nil {
		return executionadapter.ModelContextCompactionResult{}, fmt.Errorf(
			"maintenance: resolve model-context token trigger: %w",
			err,
		)
	}
	budget := newModelContextBudget(
		trigger,
		prefix,
		slices.Concat(ephemeral, request.Trailer()),
		request.TokenEstimateAdjustment(),
		newModelContextCounter(request),
	)
	plan, err := c.planCompactionWithProtectedTail(ctx, history, budget, protectedTail)
	if err != nil {
		return executionadapter.ModelContextCompactionResult{}, err
	}
	if plan.action == noCompaction {
		return unchangedModelContextResult(candidate, plan.estimatedTokens)
	}
	allowed, err := request.AllowsCompaction(ctx)
	if err != nil {
		return executionadapter.ModelContextCompactionResult{}, fmt.Errorf("maintenance: pre-compaction hooks: %w", err)
	}
	if !allowed {
		return executionadapter.ModelContextCompactionResult{}, errModelContextCompactionVetoed
	}

	replacement, summary, cutoff, prefixAfter, err := c.materializeModelContextPlan(
		ctx,
		request.SessionID(),
		plan, prefix.Discovery != nil,
	)
	if err != nil {
		return executionadapter.ModelContextCompactionResult{}, err
	}
	overBudget, estimatedTokens, err := budget.exceeded(ctx, replacement)
	if err != nil {
		return executionadapter.ModelContextCompactionResult{}, err
	}
	if overBudget {
		return executionadapter.ModelContextCompactionResult{}, errModelContextCannotFit
	}
	effective := slices.Concat(replacement, ephemeral)
	result, err := executionadapter.NewModelContextCompactionResult(
		effective,
		true,
		summary,
		len(candidate),
		estimatedTokens,
	)
	if err != nil {
		return executionadapter.ModelContextCompactionResult{}, err
	}
	if request.Durable() {
		rewrite, err := conversation.NewCompaction(len(history), cutoff, prefixAfter, replacement)
		if err != nil {
			return executionadapter.ModelContextCompactionResult{}, err
		}
		return executionadapter.NewDurableModelContextCompactionResult(effective, summary, len(candidate), estimatedTokens, rewrite)
	}
	return result, nil
}

func unchangedModelContextResult(
	candidate []chat.Message,
	estimatedTokens int,
) (executionadapter.ModelContextCompactionResult, error) {
	return executionadapter.NewModelContextCompactionResult(
		candidate,
		false,
		"",
		len(candidate),
		estimatedTokens,
	)
}

func newModelContextCounter(request executionadapter.ModelContextCompaction) modelContextInputTokenCounter {
	if !request.HasInputTokenCounter() {
		return nil
	}
	return request
}

func (c *Compactor) materializeModelContextPlan(
	ctx context.Context,
	sessionID identity.SessionID,
	plan compactionPlan,
	nativeDiscovery bool,
) (
	replacement []chat.Message,
	summary string,
	cutoff int,
	prefixAfter int,
	err error,
) {
	switch plan.action {
	case summarizeCompaction:
		retained, err := retainReplay(plan.older, nativeDiscovery)
		if err != nil {
			return nil, "", 0, 0, fmt.Errorf("maintenance: preserve context replay: %w", err)
		}
		summary, err := c.summarize(ctx, plan.older)
		if err != nil {
			return nil, "", 0, 0, fmt.Errorf("maintenance: summarize model context: %w", err)
		}
		replacement = make([]chat.Message, 0, 2+len(retained)+len(plan.recent))
		replacement = append(replacement, chat.NewSystemMessage(compactionModelPrefix+summary))
		if reminder, ok := liveStateReminder(c.liveState(ctx, sessionID)); ok {
			replacement = append(replacement, reminder)
		}
		replacement = append(replacement, retained...)
		replacement = append(replacement, plan.recent...)
		return replacement, summary, plan.cutoff, len(replacement) - len(plan.recent), nil
	default:
		return nil, "", 0, 0, errors.New("maintenance: unsupported model-context compaction plan")
	}
}

// Scope owns which records may be omitted. A tool ID is unique only within
// its proposal, so an exchange, including split replies, is one unit here.
func retainReplay(messages []chat.Message, nativeDiscovery bool) ([]chat.Message, error) {
	if err := chat.ValidateTranscript(messages); err != nil {
		return nil, err
	}
	var kept []chat.Message
	for len(messages) > 0 {
		n := 1
		for n < len(messages) && messages[n].Role == chat.RoleTool {
			n++
		}
		exchange := messages[:n]
		messages = messages[n:]
		if err := chat.ValidateContextReplacement(exchange, nil, nativeDiscovery); err != nil {
			if !errors.Is(err, chat.ErrContextReplay) {
				return nil, err
			}
			kept = append(kept, exchange...)
			continue
		}
		if n == 1 {
			continue
		}
		var results []chat.ToolResult
		for _, reply := range exchange[1:] {
			for _, part := range reply.Parts {
				result, ok, err := modeladapter.CompactToolResult(*part.ToolResult)
				if err != nil {
					return nil, err
				}
				if ok {
					results = append(results, result)
				}
			}
		}
		if len(results) == 0 {
			continue
		}
		ids := make(map[string]bool, len(results))
		for _, result := range results {
			ids[result.ID] = true
		}
		var calls []chat.Part
		for _, part := range exchange[0].Parts {
			if part.ToolCall != nil && ids[part.ToolCall.ID] {
				calls = append(calls, part)
			}
		}
		kept = append(kept, chat.NewAssistantMessage(calls...), chat.NewToolMessage(results...))
	}
	return kept, nil
}

func cloneMessages(messages []chat.Message) []chat.Message {
	cloned := make([]chat.Message, len(messages))
	for index := range messages {
		cloned[index] = messages[index].Clone()
	}
	return cloned
}

var _ executionadapter.ModelContextCompactor = (*Compactor)(nil)

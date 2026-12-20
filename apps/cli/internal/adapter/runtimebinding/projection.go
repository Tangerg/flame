package runtimebinding

import (
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func projectWork(value protocol.Run) (conversation.Run, error) {
	lineage := conversation.RootRunLineage()
	if value.ParentRunID != "" {
		child, err := conversation.NewChildRunLineage(value.ID, value.SpawnedByItemID, value.ParentRunID, value.RootRunID)
		if err != nil {
			return conversation.Run{}, err
		}
		lineage = child
	} else if value.RootRunID != value.ID || value.SpawnedByItemID != "" {
		return conversation.Run{}, errors.New("invalid root run identity")
	}
	projected := conversation.Run{
		ID: value.ID, SessionID: value.SessionID, HistoryID: value.HistoryID, Lineage: lineage,
		Model: value.Model.Model, Provider: value.Model.Provider, ReasoningEffort: value.Model.ReasoningEffort,
		Status: value.Status, CreatedAt: value.CreatedAt, FinishedAt: value.FinishedAt,
	}
	if value.Outcome != nil {
		projected.Outcome = projectRunOutcome(*value.Outcome)
	}
	return projected, nil
}

func projectRun(value protocol.RunRef) (conversation.Run, error) {
	lineage, err := projectRunLineage(value)
	if err != nil {
		return conversation.Run{}, fmt.Errorf("run %s: %w", value.ID, err)
	}
	projected := conversation.Run{
		ID: value.ID, SessionID: value.SessionID,
		Provider: value.Provider, Model: value.Model, ReasoningEffort: value.ReasoningEffort,
		Lineage: lineage,
		Status:  value.Status, ActiveSegmentID: value.ActiveSegmentID,
		CreatedAt: value.CreatedAt, FinishedAt: value.FinishedAt,
		ContextTokens: value.ContextTokens,
		Usage:         projectUsage(value.Metrics), Capabilities: value.Capabilities.Clone(),
	}
	if value.Outcome != nil {
		projected.Outcome = projectRunOutcome(*value.Outcome)
	}
	return projected, nil
}

func projectRunLineage(value protocol.RunRef) (conversation.RunLineage, error) {
	if value.SpawnedByItemID == "" && value.ParentRunID == "" && value.RootRunID == "" {
		return conversation.RootRunLineage(), nil
	}
	return conversation.NewChildRunLineage(value.ID, value.SpawnedByItemID, value.ParentRunID, value.RootRunID)
}

func projectUsage(metrics protocol.RunMetrics) conversation.Usage {
	usage := conversation.Usage{
		Steps: metrics.Steps, Duration: time.Duration(metrics.ActiveDurationMillis) * time.Millisecond,
	}
	if metrics.Usage == nil {
		return usage
	}
	projected := projectUsageBreakdown(*metrics.Usage)
	projected.Steps, projected.Duration = usage.Steps, usage.Duration
	return projected
}

func projectUsageBreakdown(value protocol.Usage) conversation.Usage {
	usage := conversation.Usage{
		InputTokens: value.InputTokens, OutputTokens: value.OutputTokens,
		CacheReadTokens: value.CacheReadTokens, CacheWriteTokens: value.CacheWriteTokens,
		ReasoningTokens: value.ReasoningTokens, ByModel: cloneUsageByModel(value.ByModel),
	}
	if value.CostUSD != nil {
		usage.CostUSD = new(*value.CostUSD)
	}
	return usage
}

func cloneUsageByModel(values map[string]protocol.ModelUsage) map[string]protocol.ModelUsage {
	if values == nil {
		return nil
	}
	projected := make(map[string]protocol.ModelUsage, len(values))
	for model, value := range values {
		projected[model] = cloneModelUsage(value)
	}
	return projected
}

func projectRunOutcome(value protocol.Outcome) conversation.Outcome {
	outcome := conversation.Outcome{Status: value.Kind, Detail: value.Detail}
	if value.Problem != nil {
		outcome.Problem = &protocol.ProblemData{Type: value.Problem.Code, Detail: value.Problem.Message, RetryAfterSeconds: int((value.Problem.RetryAfterMS + 999) / 1000)}
	}
	if value.LossReason != "" {
		outcome.Loss = &protocol.RunLoss{Reason: value.LossReason, Detail: value.Detail}
	}
	return outcome
}

func projectInterrupt(value protocol.Interrupt) (conversation.Interrupt, error) {
	if value.Payload == nil {
		return nil, fmt.Errorf("interrupt %s has no payload", value.ItemID)
	}
	switch value.Type {
	case protocol.InterruptApproval:
		tool, err := projectTool(toolProjection{invocation: value.Payload.Tool, status: protocol.ItemStatusRunning})
		if err != nil {
			return nil, fmt.Errorf("approval %s: %w", value.ItemID, err)
		}
		title := "Approve " + tool.Name
		if declared := value.Payload.Tool.Title; tool.Builtin() == "" && declared != "" && declared != tool.Name {
			title += " · " + declared
		}
		return conversation.Approval{
			RunID: value.RunID, ItemID: value.ItemID, Title: title,
			Tool: &tool, Risk: value.Payload.Risk, Cause: value.Payload.Cause,
		}, nil
	case protocol.InterruptQuestion:
		return projectQuestion(value.RunID, value.ItemID, value.Payload.Question)
	default:
		return nil, fmt.Errorf("%w: interrupt type %q is unsupported", conversation.ErrIncompatibleRuntime, value.Type)
	}
}

func projectInterrupts(values []protocol.Interrupt) ([]conversation.Interrupt, error) {
	interrupts := make([]conversation.Interrupt, 0, len(values))
	for _, value := range values {
		projected, err := projectInterrupt(value)
		if err != nil {
			return nil, err
		}
		interrupts = append(interrupts, projected)
	}
	return interrupts, nil
}

func cloneModelUsage(value protocol.ModelUsage) protocol.ModelUsage {
	if value.CostUSD != nil {
		value.CostUSD = new(*value.CostUSD)
	}
	return value
}

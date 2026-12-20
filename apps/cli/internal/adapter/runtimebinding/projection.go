package runtimebinding

import (
	"errors"
	"fmt"
	"strconv"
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
		Actions: value.Actions, Status: value.Status, CreatedAt: value.CreatedAt, FinishedAt: value.FinishedAt,
	}
	if value.Outcome != nil {
		projected.Outcome = projectRunOutcome(*value.Outcome)
	}
	return projected, nil
}

func projectMetrics(run *conversation.Run, detail *protocol.RunDetail) error {
	usage := &run.Usage
	usage.Steps = detail.Steps
	parse := func(s string) (int64, error) {
		if s == "" {
			return 0, nil
		}
		return strconv.ParseInt(s, 10, 64)
	}
	var active int64
	for _, field := range []struct {
		value  string
		target *int64
	}{
		{detail.ActiveMS, &active}, {detail.ContextTokens, &run.ContextTokens},
		{detail.Usage.Input, &usage.InputTokens}, {detail.Usage.Output, &usage.OutputTokens},
		{detail.Usage.CacheRead, &usage.CacheReadTokens}, {detail.Usage.CacheWrite, &usage.CacheWriteTokens},
		{detail.Usage.Reasoning, &usage.ReasoningTokens},
	} {
		value, err := parse(field.value)
		if err != nil {
			return fmt.Errorf("run %s metrics: %w", run.ID, err)
		}
		*field.target = value
	}
	usage.Duration = time.Duration(active) * time.Millisecond
	if money := detail.Usage.Cost; money != nil && money.Currency == "USD" {
		cost, err := strconv.ParseFloat(money.Amount, 64)
		if err != nil {
			return fmt.Errorf("run %s cost: %w", run.ID, err)
		}
		usage.CostUSD = &cost
	}
	return nil
}

func projectRunOutcome(value protocol.Outcome) conversation.Outcome {
	outcome := conversation.Outcome{Status: value.Kind, Detail: value.Detail, Problem: value.Problem.Clone()}
	if value.LossReason != "" {
		outcome.Loss = &conversation.Loss{Reason: value.LossReason, Detail: value.Detail}
	}
	return outcome
}

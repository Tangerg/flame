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
		TaskLabel: value.TaskLabel, GoalID: value.GoalID,
		Model: value.Model.Model, Provider: value.Model.Provider, ReasoningEffort: value.Model.ReasoningEffort,
		Actions: value.Actions, Status: value.Status, Stopping: value.Stopping, Recovering: value.Recovering, CreatedAt: value.CreatedAt, FinishedAt: value.FinishedAt,
	}
	if value.Outcome != nil {
		projected.Outcome = conversation.Outcome(*value.Outcome).Clone()
	}
	return projected, nil
}

func projectMetrics(run *conversation.Run, detail *protocol.RunDetail) error {
	active, err := time.ParseDuration(detail.ActiveMS + "ms")
	if err != nil {
		return fmt.Errorf("run %s active duration: %w", run.ID, err)
	}
	run.ContextTokens = detail.ContextTokens
	run.Usage = conversation.Usage{Tokens: detail.Usage, Steps: detail.Steps, Duration: active}.Clone()
	return nil
}

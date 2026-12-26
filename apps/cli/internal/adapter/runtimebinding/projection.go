package runtimebinding

import (
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func projectRun(value protocol.Run) (conversation.Run, error) {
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
	active, err := time.ParseDuration(value.ActiveMS + "ms")
	if err != nil {
		return conversation.Run{}, fmt.Errorf("run %s active duration: %w", value.ID, err)
	}
	projected := conversation.Run{
		ID: value.ID, SessionID: value.SessionID, HistoryID: value.HistoryID, Lineage: lineage, OpeningItemID: value.OpeningItemID,
		TaskLabel: value.TaskLabel, GoalID: value.GoalID,
		Model: value.Model.Model, Provider: value.Model.Provider, ReasoningEffort: value.Model.ReasoningEffort,
		Actions: value.Actions, Status: value.Status, Stopping: value.Stopping, Recovering: value.Recovering, CreatedAt: value.CreatedAt, FinishedAt: value.FinishedAt,
		Work: conversation.Work{ActiveDuration: active, ContextTokens: value.ContextTokens, Usage: value.Usage},
	}
	if value.Outcome != nil {
		projected.Outcome = conversation.Outcome(*value.Outcome).Clone()
	}
	return projected, nil
}

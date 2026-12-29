package sessions

import (
	"cmp"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
)

func ownHistory(snapshot HistorySnapshot) (HistorySnapshot, error) {
	if err := snapshot.validateHistory(); err != nil {
		return HistorySnapshot{}, err
	}
	owned := snapshot.clone()
	sortRunsParentFirst(owned.Runs)
	return owned, nil
}

func (s HistorySnapshot) clone() HistorySnapshot {
	inputs := slices.Clone(s.Inputs)
	for i := range inputs {
		inputs[i].Body = inputs[i].Body.Clone()
	}
	return HistorySnapshot{
		Inputs:  inputs,
		Session: s.Session, Messages: cloneSnapshotMessages(s.Messages),
		Runs: slices.Clone(s.Runs), Items: slices.Clone(s.Items),
		ToolResults: slices.Clone(s.ToolResults),
	}
}

func cloneSnapshotMessages(messages []chat.Message) []chat.Message {
	owned := make([]chat.Message, len(messages))
	for index, message := range messages {
		owned[index] = message.Clone()
	}
	return owned
}

func sortRunsParentFirst(history []HistoryRun) {
	byID := make(map[identity.RunID]run.Run, len(history))
	for _, r := range history {
		byID[r.ID()] = r.Run
	}
	depths := make(map[identity.RunID]int, len(history))
	var depth func(run.Run) int
	depth = func(r run.Run) int {
		if known, ok := depths[r.ID()]; ok {
			return known
		}
		if r.Lineage().IsRoot() {
			depths[r.ID()] = 0
			return 0
		}
		value := depth(byID[r.Lineage().ParentRunID()]) + 1
		depths[r.ID()] = value
		return value
	}
	slices.SortStableFunc(history, func(left, right HistoryRun) int {
		return cmp.Compare(depth(left.Run), depth(right.Run))
	})
}

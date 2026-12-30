package sessions

import (
	"slices"

	"github.com/Tangerg/scope/core/chat"
)

func ownHistory(snapshot HistorySnapshot) (HistorySnapshot, error) {
	if err := snapshot.validateHistory(); err != nil {
		return HistorySnapshot{}, err
	}
	return snapshot.clone(), nil
}

func (s HistorySnapshot) clone() HistorySnapshot {
	inputs := slices.Clone(s.Inputs)
	for i := range inputs {
		inputs[i].Body = inputs[i].Body.Clone()
	}
	return HistorySnapshot{
		InheritedThrough: s.InheritedThrough, Inputs: inputs,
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

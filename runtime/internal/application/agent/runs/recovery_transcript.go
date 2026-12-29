package runs

import (
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

func validateRecoveryTranscript(tree recoveryRunTree, items []transcript.Item) error {
	sessionID := tree.root.SessionID()
	seen := make(map[identity.ItemID]int, len(items))
	for index, item := range items {
		if item.SessionID() != sessionID {
			return fmt.Errorf(
				"runs: recovery transcript item[%d] %q belongs to session %q, want %q",
				index,
				item.ID(),
				item.SessionID(),
				sessionID,
			)
		}
		if first, duplicate := seen[item.ID()]; duplicate {
			return fmt.Errorf(
				"runs: recovery transcript item[%d] %q duplicates item[%d] identity",
				index,
				item.ID(),
				first,
			)
		}
		seen[item.ID()] = index
		if item.Status() == transcript.ItemRunning {
			if _, active := tree.runsByID[item.RunID()]; !active {
				return fmt.Errorf(
					"runs: recovery transcript running item[%d] %q has no owner in active tree %q",
					index,
					item.ID(),
					tree.root.ID(),
				)
			}
		}
	}
	return nil
}

func validateOpenToolAttempts(tree recoveryRunTree, items []transcript.Item, attempts []OwnedToolAttempt) error {
	itemsByID := make(map[identity.ItemID]transcript.Item, len(items))
	for _, item := range items {
		itemsByID[item.ID()] = item
	}
	for index, invocation := range attempts {
		owner, active := tree.runsByID[invocation.RunID]
		if !active {
			continue
		}
		if invocation.SegmentID != owner.ActiveSegmentID() {
			return fmt.Errorf(
				"runs: open tool invocation[%d] belongs to segment %q, want active segment %q for run %q",
				index,
				invocation.SegmentID,
				owner.ActiveSegmentID(),
				invocation.RunID,
			)
		}
		item, present := itemsByID[invocation.ItemID]
		if !present {
			return fmt.Errorf(
				"runs: open tool invocation[%d] %q has no recovery transcript item %q",
				index,
				invocation.CallID,
				invocation.ItemID,
			)
		}
		if item.RunID() != invocation.RunID {
			return fmt.Errorf(
				"runs: open tool invocation[%d] %q item %q belongs to run %q, want %q",
				index,
				invocation.CallID,
				item.ID(),
				item.RunID(),
				invocation.RunID,
			)
		}
		if item.Kind() != transcript.ToolCall || item.Status() != transcript.ItemRunning {
			return fmt.Errorf(
				"runs: open tool invocation[%d] %q item %q is not a running tool call",
				index,
				invocation.CallID,
				item.ID(),
			)
		}
	}
	return nil
}

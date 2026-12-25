package runs

import (
	"fmt"
	"time"

	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
)

func recoverLostTree(
	tree recoveryRunTree,
	items []transcript.Item,
	closure recoveryConversationClosure,
	finishedAt time.Time,
	ending rundomain.Lost,
	tools []OwnedToolAttempt,
) (LostTreeRecovery, error) {
	lost := LostTreeRecovery{
		runs:    make([]rundomain.Replacement, 0, len(tree.postorder)),
		closure: closure,
	}
	messageMark := closure.previousCount + len(closure.messages)
	for _, runID := range tree.postorder {
		active := tree.runsByID[runID]
		for _, item := range items {
			if item.RunID() != active.ID() || item.Status() != transcript.ItemRunning {
				continue
			}
			failure := tool.Failure{Kind: tool.FailureCanceled}
			for _, open := range tools {
				if open.ItemID == item.ID() {
					failure = interruptedToolCall(ending, open)
				}
			}
			itemReplacement, err := item.AbandonToolCall(failure, finishedAt)
			if err != nil {
				return LostTreeRecovery{}, fmt.Errorf("runs: recover lost Item %q: %w", item.ID(), err)
			}
			lost.items = append(lost.items, itemReplacement)
		}

		replacement, err := active.Replace().Terminate(rundomain.Termination{
			Ending: ending, FinishedAt: finishedAt, MessageMark: active.Lineage().MessageMark(messageMark),
		})
		if err != nil {
			return LostTreeRecovery{}, fmt.Errorf("runs: recover lost Run %q: %w", active.ID(), err)
		}
		lost.runs = append(lost.runs, replacement)
	}
	return lost, nil
}

func interruptedToolCall(ending rundomain.Lost, open OwnedToolAttempt) tool.Failure {
	return unansweredToolCall(ending, open.Effect, "the runtime stopped before the call returned")
}

package runs

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// Only the root's last commit can answer calls that never returned.
func (e EventCommit) TerminalToolReply() conversation.UnansweredReply {
	if !e.endsRoot() {
		return nil
	}
	sources := make(map[identity.ItemID]string, len(e.ToolInvocations))
	for _, attempt := range e.ToolInvocations {
		if attempt.State == ToolInvocationIncomplete {
			sources[attempt.ItemID] = attempt.SourceCallID
		}
	}
	failures := make(map[string]tool.Failure, len(sources))
	for _, write := range e.Items {
		item := write.Item()
		if id, ok := sources[item.ID()]; ok {
			if failure, failed := item.ToolFailure(); failed {
				failures[id] = failure
			}
		}
	}
	ending, _ := e.Run.Ending()
	return terminalToolReply(ending, failures)
}

func terminalToolReply(ending run.Ending, failures map[string]tool.Failure) conversation.UnansweredReply {
	return func(callID string) string {
		return unansweredReply(ending, failures[callID])
	}
}

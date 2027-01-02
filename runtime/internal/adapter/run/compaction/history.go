package compaction

import (
	"fmt"
	"reflect"
	"slices"

	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

// Before rewriting the durable prefix, locate any suffix still owned by Scope.
// Search results are disclosed again against this Run's tools. Consecutive
// unannotated tool replies may have been recorded as one message.
func ephemeralStart(offered, stored []chat.Message) (int, error) {
	original := len(offered)
	for index := 0; len(stored) > 0; index++ {
		if len(offered) == 0 {
			return 0, fmt.Errorf("compaction: conversation ends before durable message %d", index)
		}
		var current, saved chat.Message
		current, offered = nextMessage(offered)
		saved, stored = nextMessage(stored)
		if reflect.DeepEqual(current, saved) {
			continue
		}
		// Scope escapes HTML in raw provider JSON. Storage can spell the
		// same value differently even when the messages agree.
		a, err := scoperun.EncodePayload(current)
		if err != nil {
			return 0, fmt.Errorf("compaction: offered message %d: %w", index, err)
		}
		b, err := scoperun.EncodePayload(saved)
		if err != nil {
			return 0, fmt.Errorf("compaction: stored message %d: %w", index, err)
		}
		if !a.Equal(b) {
			return 0, fmt.Errorf("compaction: offered conversation differs at durable message %d", index)
		}
	}
	return original - len(offered), nil
}

func nextMessage(messages []chat.Message) (chat.Message, []chat.Message) {
	current, rest := messages[0], messages[1:]
	if current.Role != chat.RoleTool {
		return current, rest
	}
	current.Parts = slices.Clone(current.Parts)
	for current.Metadata.Len() == 0 && len(rest) > 0 && rest[0].Role == chat.RoleTool && rest[0].Metadata.Len() == 0 {
		current.Parts = append(current.Parts, rest[0].Parts...)
		rest = rest[1:]
	}
	for index, part := range current.Parts {
		if value := part.ToolResult; value != nil && value.Discovery != nil {
			result := *value
			result.Discovery = nil
			current.Parts[index].ToolResult = &result
		}
	}
	return current, rest
}

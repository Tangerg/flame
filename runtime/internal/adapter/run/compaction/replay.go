package compaction

import (
	"errors"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/scope/core/chat"
)

// Scope owns which records may be omitted. A tool ID is unique only within
// its proposal, so an exchange, including split replies, is one unit here.
func retainReplay(messages []chat.Message, nativeDiscovery bool) ([]chat.Message, error) {
	if err := chat.ValidateTranscript(messages); err != nil {
		return nil, err
	}
	var kept []chat.Message
	for len(messages) > 0 {
		n := 1
		for n < len(messages) && messages[n].Role == chat.RoleTool {
			n++
		}
		exchange := messages[:n]
		messages = messages[n:]
		if err := chat.ValidateContextReplacement(exchange, nil, nativeDiscovery); err != nil {
			if !errors.Is(err, chat.ErrContextReplay) {
				return nil, err
			}
			kept = append(kept, exchange...)
			continue
		}
		if n == 1 {
			continue
		}
		var results []chat.ToolResult
		for _, reply := range exchange[1:] {
			for _, part := range reply.Parts {
				result, ok, err := modeladapter.CompactToolResult(*part.ToolResult)
				if err != nil {
					return nil, err
				}
				if ok {
					results = append(results, result)
				}
			}
		}
		if len(results) == 0 {
			continue
		}
		ids := make(map[string]bool, len(results))
		for _, result := range results {
			ids[result.ID] = true
		}
		var calls []chat.Part
		for _, part := range exchange[0].Parts {
			if part.ToolCall != nil && ids[part.ToolCall.ID] {
				calls = append(calls, part)
			}
		}
		kept = append(kept, chat.NewAssistantMessage(calls...), chat.NewToolMessage(results...))
	}
	return kept, nil
}

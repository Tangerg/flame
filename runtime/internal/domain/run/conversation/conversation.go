package conversation

import (
	"errors"
	"fmt"

	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

var errInvalid = errors.New("conversation: invalid")

func ValidateMessages(messages []chat.Message) error {
	for index, message := range messages {
		if err := message.Validate(); err != nil {
			return fmt.Errorf("%w: message[%d]: %w", errInvalid, index, err)
		}
	}
	return nil
}

// UnansweredReply gives the model a reason for a missing result when its Run ends.
type UnansweredReply func(callID string) string

// CloseToolRound answers one model response in its original call order.
// Until the Run ends, an unpublished result keeps the entire round open.
func CloseToolRound(calls []chat.ToolCall, results []chat.ToolResult, missing UnansweredReply) ([]chat.Message, error) {
	byCall := make(map[string]chat.ToolResult, len(results))
	for _, result := range results {
		if _, repeated := byCall[result.ID]; repeated {
			return nil, fmt.Errorf("%w: tool result %q is repeated", errInvalid, result.ID)
		}
		byCall[result.ID] = result
	}
	ordered := make([]chat.ToolResult, 0, len(calls))
	for _, call := range calls {
		result, found := byCall[call.ID]
		if !found {
			if missing == nil {
				return nil, nil
			}
			result = chat.ToolResult{
				ID: call.ID, Name: call.Name, Output: toolcontract.NewTextOutput(missing(call.ID)), IsError: true,
			}
		}
		if result.Name != call.Name {
			return nil, fmt.Errorf("%w: tool result %q names %q, want %q", errInvalid, result.ID, result.Name, call.Name)
		}
		delete(byCall, call.ID)
		ordered = append(ordered, result)
	}
	for id := range byCall {
		return nil, fmt.Errorf("%w: tool result %q has no unresolved tool call", errInvalid, id)
	}
	message := chat.NewToolMessage(ordered...)
	if err := message.Validate(); err != nil {
		return nil, fmt.Errorf("%w: closing tool message: %w", errInvalid, err)
	}
	return []chat.Message{message}, nil
}

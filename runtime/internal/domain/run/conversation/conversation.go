package conversation

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/scope/core/chat"
)

var (
	errInvalid  = errors.New("conversation: invalid")
	ErrNotEmpty = errors.New("conversation: seed requires an empty conversation")
)

func ValidateMessages(messages []chat.Message) error {
	for index, message := range messages {
		if err := message.Validate(); err != nil {
			return fmt.Errorf("%w: message[%d]: %w", errInvalid, index, err)
		}
	}
	return nil
}

type OpenToolCalls struct {
	ordered []chat.ToolCall
	current map[string]int
}

func FindOpenToolCalls(messages []chat.Message) (*OpenToolCalls, error) {
	if err := ValidateMessages(messages); err != nil {
		return nil, err
	}
	calls := &OpenToolCalls{current: make(map[string]int)}
	for _, message := range messages {
		for _, part := range message.Parts {
			calls.observe(part)
		}
	}
	return calls, nil
}

func (calls *OpenToolCalls) observe(part chat.Part) {
	if call := part.ToolCall; call != nil {
		calls.open(*call)
	}
	if result := part.ToolResult; result != nil {
		delete(calls.current, result.ID)
	}
}

func (calls *OpenToolCalls) open(call chat.ToolCall) {
	if _, alreadyOpen := calls.current[call.ID]; alreadyOpen {
		return
	}
	calls.current[call.ID] = len(calls.ordered)
	calls.ordered = append(calls.ordered, call)
}

func (calls *OpenToolCalls) Empty() bool { return len(calls.current) == 0 }

// Unanswered lists the open calls without one of these results, in call order.
func (calls *OpenToolCalls) Unanswered(results []chat.ToolResult) []chat.ToolCall {
	var unanswered []chat.ToolCall
	for position, call := range calls.ordered {
		if opened, present := calls.current[call.ID]; !present || opened != position {
			continue
		}
		if !slices.ContainsFunc(results, func(result chat.ToolResult) bool { return result.ID == call.ID }) {
			unanswered = append(unanswered, call)
		}
	}
	return unanswered
}

// Close answers every open call in one Tool message.
func (calls *OpenToolCalls) Close(results []chat.ToolResult) ([]chat.Message, error) {
	byCall := make(map[string]chat.ToolResult, len(results))
	for _, result := range results {
		if _, repeated := byCall[result.ID]; repeated {
			return nil, fmt.Errorf("%w: ToolResult %q is repeated", errInvalid, result.ID)
		}
		byCall[result.ID] = result
	}
	open := calls.Unanswered(nil)
	ordered := make([]chat.ToolResult, 0, len(open))
	for _, call := range open {
		result, found := byCall[call.ID]
		switch {
		case !found:
			return nil, fmt.Errorf("%w: ToolCall %q has no ToolResult", errInvalid, call.ID)
		case result.Name != call.Name:
			return nil, fmt.Errorf("%w: ToolResult %q names %q, want %q", errInvalid, result.ID, result.Name, call.Name)
		}
		delete(byCall, call.ID)
		ordered = append(ordered, result)
	}
	for id := range byCall {
		return nil, fmt.Errorf("%w: ToolResult %q has no unresolved ToolCall", errInvalid, id)
	}
	if len(ordered) == 0 {
		return nil, nil
	}
	message := chat.NewToolMessage(ordered...)
	if err := message.Validate(); err != nil {
		return nil, fmt.Errorf("%w: closing Tool message: %w", errInvalid, err)
	}
	return []chat.Message{message}, nil
}

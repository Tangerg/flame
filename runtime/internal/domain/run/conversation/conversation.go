package conversation

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/scope/core/chat"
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

func (c *OpenToolCalls) observe(part chat.Part) {
	if call := part.ToolCall; call != nil {
		c.open(*call)
	}
	if result := part.ToolResult; result != nil {
		delete(c.current, result.ID)
	}
}

func (c *OpenToolCalls) open(call chat.ToolCall) {
	if _, alreadyOpen := c.current[call.ID]; alreadyOpen {
		return
	}
	c.current[call.ID] = len(c.ordered)
	c.ordered = append(c.ordered, call)
}

func (c *OpenToolCalls) Empty() bool { return len(c.current) == 0 }

// Unanswered lists the open calls without one of these results, in call order.
func (c *OpenToolCalls) Unanswered(results []chat.ToolResult) []chat.ToolCall {
	var unanswered []chat.ToolCall
	for position, call := range c.ordered {
		if opened, present := c.current[call.ID]; !present || opened != position {
			continue
		}
		if !slices.ContainsFunc(results, func(result chat.ToolResult) bool { return result.ID == call.ID }) {
			unanswered = append(unanswered, call)
		}
	}
	return unanswered
}

// Close answers every open call in one Tool message.
func (c *OpenToolCalls) Close(results []chat.ToolResult) ([]chat.Message, error) {
	byCall := make(map[string]chat.ToolResult, len(results))
	for _, result := range results {
		if _, repeated := byCall[result.ID]; repeated {
			return nil, fmt.Errorf("%w: tool result %q is repeated", errInvalid, result.ID)
		}
		byCall[result.ID] = result
	}
	open := c.Unanswered(nil)
	ordered := make([]chat.ToolResult, 0, len(open))
	for _, call := range open {
		result, found := byCall[call.ID]
		switch {
		case !found:
			return nil, fmt.Errorf("%w: tool call %q has no tool result", errInvalid, call.ID)
		case result.Name != call.Name:
			return nil, fmt.Errorf("%w: tool result %q names %q, want %q", errInvalid, result.ID, result.Name, call.Name)
		}
		delete(byCall, call.ID)
		ordered = append(ordered, result)
	}
	for id := range byCall {
		return nil, fmt.Errorf("%w: tool result %q has no unresolved tool call", errInvalid, id)
	}
	if len(ordered) == 0 {
		return nil, nil
	}
	message := chat.NewToolMessage(ordered...)
	if err := message.Validate(); err != nil {
		return nil, fmt.Errorf("%w: closing tool message: %w", errInvalid, err)
	}
	return []chat.Message{message}, nil
}

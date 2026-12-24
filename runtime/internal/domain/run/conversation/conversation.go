package conversation

import (
	"errors"
	"fmt"
	"slices"

	toolcontract "github.com/Tangerg/scope/core/tool"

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

// AnsweredBy reports whether results settle every open call.
func (calls *OpenToolCalls) AnsweredBy(results []chat.ToolResult) bool {
	for id := range calls.current {
		if !slices.ContainsFunc(results, func(result chat.ToolResult) bool { return result.ID == id }) {
			return false
		}
	}
	return !calls.Empty()
}

func (calls *OpenToolCalls) Close(fallback string, resultsFromTools []chat.ToolResult) ([]chat.Message, error) {
	completed, err := newCompletedToolResults(resultsFromTools)
	if err != nil {
		return nil, err
	}
	results := make([]chat.ToolResult, 0, len(calls.current))
	for position, unresolved := range calls.ordered {
		if opened, present := calls.current[unresolved.ID]; !present || opened != position {
			continue
		}
		result, err := completed.resolve(unresolved, fallback)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	for id := range completed {
		return nil, fmt.Errorf(
			"%w: completed ToolResult %q has no unresolved ToolCall",
			errInvalid,
			id,
		)
	}
	if len(results) == 0 {
		return nil, nil
	}
	message := chat.NewToolMessage(results...)
	if err := message.Validate(); err != nil {
		return nil, fmt.Errorf("%w: closing Tool message: %w", errInvalid, err)
	}
	return []chat.Message{message}, nil
}

type completedToolResults map[string]chat.ToolResult

func newCompletedToolResults(results []chat.ToolResult) (completedToolResults, error) {
	completed := make(completedToolResults, len(results))
	for _, result := range results {
		if _, duplicate := completed[result.ID]; duplicate {
			return nil, fmt.Errorf(
				"%w: completed ToolResult %q is repeated",
				errInvalid,
				result.ID,
			)
		}
		completed[result.ID] = result
	}
	return completed, nil
}

func (results completedToolResults) resolve(
	call chat.ToolCall,
	fallback string,
) (chat.ToolResult, error) {
	if result, found := results[call.ID]; found {
		if result.Name != call.Name {
			return chat.ToolResult{}, fmt.Errorf(
				"%w: completed ToolResult %q names %q, want %q",
				errInvalid,
				result.ID,
				result.Name,
				call.Name,
			)
		}
		delete(results, call.ID)
		return result, nil
	}
	return chat.ToolResult{
		ID: call.ID, Name: call.Name,
		Output: toolcontract.NewTextOutput(fallback), IsError: true,
	}, nil
}

package execution

import (
	"context"
	"errors"
	"slices"

	"github.com/Tangerg/scope/agent/interaction"
	"github.com/Tangerg/scope/core/chat"
)

// commitRejectedToolFeedback publishes the results of calls that Scope rejected
// with their whole round. It answers them without an Effect, so the request that
// carries the answers is the first commit to hold them.
func (i *interactionSession) commitRejectedToolFeedback(ctx context.Context, preparation modelCallSource, request *chat.Request) error {
	if preparation.sequence < 2 {
		return nil
	}
	calls, results := latestToolRound(request.Messages)
	for index, proposed := range calls {
		call := settledCall{
			process: preparation.effect.Process, sequence: preparation.sequence - 1,
			entry: interaction.ResultEntry{ToolCallIndex: uint32(index), Call: proposed, Disposition: interaction.ResultRejected},
		}
		identity, err := call.identity()
		if err != nil {
			return err
		}
		_, published, err := i.executionTrees.PublishedResult(ctx, i.start.SessionID, identity.String())
		if err != nil {
			return err
		}
		if published {
			continue
		}
		var answered bool
		call.entry.Result, answered = results[proposed.ID]
		if !answered || call.entry.Result.Name != proposed.Name {
			return errors.New("execution: canonical context lost a proposed Tool's feedback")
		}
		if !call.entry.Result.IsError {
			return errors.New("execution: unexecuted Tool proposal has successful feedback")
		}
		member, result, err := i.toolResult(call)
		if err != nil {
			return err
		}
		if err := i.commitFact(ctx, member, result); err != nil {
			return err
		}
	}
	return nil
}

// latestToolRound returns the calls of the newest model response and the
// results that answer them.
func latestToolRound(messages []chat.Message) ([]chat.ToolCall, map[string]chat.ToolResult) {
	results := make(map[string]chat.ToolResult)
	for _, message := range slices.Backward(messages) {
		if message.Role == chat.RoleAssistant {
			return message.ToolCalls(), results
		}
		for _, part := range message.Parts {
			if part.ToolResult != nil {
				results[part.ToolResult.ID] = *part.ToolResult
			}
		}
	}
	return nil, nil
}

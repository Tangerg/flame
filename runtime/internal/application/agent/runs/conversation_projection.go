package runs

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type ToolResultPublications interface {
	UnpublishedToolResults(ctx context.Context, sessionID identity.SessionID, runID identity.RunID) ([]chat.ToolResult, error)
}

// Only the latest model response can have unpublished results. A terminal
// boundary must also account for the calls that never returned.
func TerminalConversation(
	ctx context.Context, publications ToolResultPublications,
	sessionID identity.SessionID, runID identity.RunID, newest chat.Message,
	ending run.Ending, unanswered map[string]tool.Failure,
) ([]chat.Message, error) {
	return closeToolRound(ctx, publications, sessionID, runID, newest, func(call chat.ToolCall) chat.ToolResult {
		return chat.ToolResult{
			ID: call.ID, Name: call.Name, Output: toolcontract.NewTextOutput(unansweredReply(ending, unanswered[call.ID])), IsError: true,
		}
	})
}

func SettledToolRound(
	ctx context.Context, publications ToolResultPublications,
	sessionID identity.SessionID, runID identity.RunID, newest chat.Message,
) ([]chat.Message, error) {
	return closeToolRound(ctx, publications, sessionID, runID, newest, nil)
}

func closeToolRound(
	ctx context.Context, publications ToolResultPublications,
	sessionID identity.SessionID, runID identity.RunID, newest chat.Message,
	missing func(chat.ToolCall) chat.ToolResult,
) ([]chat.Message, error) {
	if err := newest.Validate(); err != nil {
		return nil, fmt.Errorf("runs: invalid latest message: %w", err)
	}
	calls := newest.ToolCalls()
	if len(calls) == 0 {
		return nil, nil
	}
	results, err := publications.UnpublishedToolResults(ctx, sessionID, runID)
	if err != nil {
		return nil, fmt.Errorf("runs: read exact tool results of run %q: %w", runID, err)
	}
	return conversation.CloseToolRound(calls, results, missing)
}

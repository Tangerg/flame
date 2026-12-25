package runs

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	corechat "github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type ToolResultPublications interface {
	UnpublishedToolResults(ctx context.Context, sessionID identity.SessionID, runID identity.RunID) ([]corechat.ToolResult, error)
}

// TerminalConversation answers every call the end of its Run left open. A call
// that was started ended as unanswered says, under the model's own call ID;
// every other one never ran.
func TerminalConversation(
	ctx context.Context,
	publications ToolResultPublications,
	sessionID identity.SessionID, runID identity.RunID,
	messages []corechat.Message,
	ending run.Ending,
	unanswered map[string]tool.Failure,
) ([]corechat.Message, error) {
	open, results, err := openToolRound(ctx, publications, sessionID, runID, messages)
	if err != nil {
		return nil, err
	}
	for _, call := range open.Unanswered(results) {
		failure, started := unanswered[call.ID]
		if !started {
			failure = AbandonedToolCall(ending)
		}
		results = append(results, corechat.ToolResult{
			ID: call.ID, Name: call.Name, Output: toolcontract.NewTextOutput(failure.Detail), IsError: true,
		})
	}
	return open.Close(results)
}

// SettledToolRound answers the newest response once every call it proposed has
// a published result. Until then the round stays open.
func SettledToolRound(
	ctx context.Context,
	publications ToolResultPublications,
	sessionID identity.SessionID, runID identity.RunID,
	messages []corechat.Message,
) ([]corechat.Message, error) {
	open, results, err := openToolRound(ctx, publications, sessionID, runID, messages)
	if err != nil || len(open.Unanswered(results)) > 0 {
		return nil, err
	}
	return open.Close(results)
}

func openToolRound(
	ctx context.Context,
	publications ToolResultPublications,
	sessionID identity.SessionID, runID identity.RunID,
	messages []corechat.Message,
) (*conversation.OpenToolCalls, []corechat.ToolResult, error) {
	open, err := conversation.FindOpenToolCalls(messages)
	if err != nil || open.Empty() {
		return open, nil, err
	}
	results, err := publications.UnpublishedToolResults(ctx, sessionID, runID)
	if err != nil {
		return nil, nil, fmt.Errorf("runs: read exact Tool results of Run %q: %w", runID, err)
	}
	return open, results, nil
}

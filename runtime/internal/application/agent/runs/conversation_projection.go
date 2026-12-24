package runs

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	corechat "github.com/Tangerg/scope/core/chat"
)

type ToolResultPublications interface {
	UnpublishedToolResults(ctx context.Context, sessionID identity.SessionID, runID identity.RunID) ([]corechat.ToolResult, error)
}

func TerminalConversation(
	ctx context.Context,
	publications ToolResultPublications,
	sessionID identity.SessionID, runID identity.RunID,
	messages []corechat.Message,
	ending run.Ending,
) ([]corechat.Message, error) {
	open, results, err := openToolRound(ctx, publications, sessionID, runID, messages)
	if err != nil || open.Empty() {
		return nil, err
	}
	return open.Close(terminalToolResult(ending), results)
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
	if err != nil || !open.AnsweredBy(results) {
		return nil, err
	}
	return open.Close("", results)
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

func terminalToolResult(ending run.Ending) string {
	switch ending := ending.(type) {
	case run.Canceled:
		if ending.Detail != "" {
			return "tool call canceled before completion: " + ending.Detail
		}
		return "tool call canceled before completion"
	case run.TimedOut:
		return "tool call did not complete before the run timed out"
	case run.Lost:
		return lostToolResult
	case run.Failed:
		return "tool call did not complete because the run failed"
	default:
		return "tool call ended without a result before the run finished"
	}
}

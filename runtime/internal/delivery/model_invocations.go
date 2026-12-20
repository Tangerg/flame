package delivery

import (
	"context"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/scope/core/chat"
)

func (s *Handler) ListInvocations(ctx context.Context, in protocol.ListInvocationsRequest) (*protocol.Page[protocol.Invocation], error) {
	sessionID, err := sessionParameter(in.SessionID)
	if err != nil {
		return nil, err
	}
	if in.HistoryID == "" {
		return nil, protocol.ErrInvalidParams
	}
	limit, position, err := s.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	runID, err := runParameter(in.RunID)
	if err != nil {
		return nil, err
	}
	page, err := s.queries.ListModelInvocationPage(ctx, runID, sessionID, in.HistoryID, position, limit)
	if err != nil {
		return nil, wireItemScopeError(wirePageError(err))
	}
	rows := make([]protocol.Invocation, len(page.Rows))
	for index, row := range page.Rows {
		rows[index] = presentInvocation(ctx, in.SessionKey, runID, row)
	}
	return protocol.NewPageWithCursor(rows, s.pageCursor(ctx, page.NextCursor)), nil
}
func presentInvocation(ctx context.Context, key protocol.SessionKey, runID identity.RunID, row runs.ModelInvocationCommit) protocol.Invocation {
	out := protocol.Invocation{SessionKey: key, ID: row.CallID, RunID: runID.String(), Origin: row.Purpose.String(), Requested: presentSessionModel(row.Requested), StartedAt: row.StartedAt, EndedAt: row.FinishedAt, State: modelInvocationStates.mustWire(row.State), FirstOutputMS: row.FirstOutputLatencyMillis, Usage: reportedUsage(row.ReportedUsage())}
	if _, delegated := operation.ActorFrom(ctx); !delegated && row.KnownResponse != nil {
		out.ObservedText = row.KnownResponse.Text()
	}
	return out
}
func reportedUsage(usage *chat.Usage) *protocol.TokenUsage {
	if usage == nil {
		return nil
	}
	count := func(n *int64) string {
		if n == nil {
			return ""
		}
		return strconv.FormatInt(*n, 10)
	}
	return &protocol.TokenUsage{Input: count(&usage.InputTokens), Output: count(&usage.OutputTokens), CacheRead: count(usage.CacheReadInputTokens), CacheWrite: count(usage.CacheWriteInputTokens), Reasoning: count(usage.ReasoningTokens), Completeness: protocol.UsageComplete}
}

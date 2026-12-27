package runtimebinding

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) GetRun(ctx context.Context, target protocol.GetRunRequest) (*protocol.RunDetail, error) {
	if err := protocol.ValidateRunID(target.RunID); err != nil {
		return nil, fmt.Errorf("get run: %w", err)
	}
	value, err := r.client.GetRun(ctx, target)
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.Run.ID != target.RunID || value.Run.SessionID != target.SessionID || value.Run.HistoryID != target.HistoryID {
		return nil, runtimeContractViolation("get run returned a different target for %q", target.RunID)
	}
	return value, nil
}

func (r *Connection) ListRuns(ctx context.Context, query conversation.RunQuery) (protocol.Page[protocol.Run], error) {
	pages := pagination.FromCursor(query.Cursor)
	return r.listRuns(ctx, query, &pages)
}

func (r *Connection) listRuns(ctx context.Context, query conversation.RunQuery, pages *pagination.Traversal) (protocol.Page[protocol.Run], error) {
	query.Cursor = pages.Cursor()
	if err := query.Validate(); err != nil {
		return protocol.Page[protocol.Run]{}, err
	}
	if query.IncludeDescendants {
		if err := r.requireFeature(protocol.FeatureChildRuns); err != nil {
			return protocol.Page[protocol.Run]{}, err
		}
	}
	limit := query.PageSize.Rows()
	statuses := slices.Clone(query.Statuses)
	if len(statuses) == 0 {
		statuses = nil
	}
	page, err := r.client.ListRuns(ctx, protocol.ListRunsRequest{
		SessionID: query.SessionID, HistoryID: query.HistoryID, Status: statuses, IncludeChildren: query.IncludeDescendants,
		PageQuery: protocol.PageQuery{Cursor: query.Cursor, Limit: &limit},
	})
	if err != nil {
		return protocol.Page[protocol.Run]{}, classifyError(err)
	}
	return checkedRunPage(page, query, limit, pages)
}

func (r *Connection) ReadSessionRuns(ctx context.Context, key protocol.SessionKey) ([]protocol.Run, error) {
	query := conversation.RunQuery{
		SessionID: key.SessionID, HistoryID: key.HistoryID,
		IncludeDescendants: r.SupportsFeature(protocol.FeatureChildRuns),
		PageSize:           conversation.MaximumPageSize(),
	}
	var result []protocol.Run
	var pages pagination.Traversal
	for {
		page, err := r.listRuns(ctx, query, &pages)
		if err != nil {
			return nil, err
		}
		result = append(result, page.Data...)
		if page.NextCursor == "" {
			slices.Reverse(result)
			return result, nil
		}
	}
}

func checkedRunPage(page *protocol.Page[protocol.Run], query conversation.RunQuery, limit int, pages *pagination.Traversal) (protocol.Page[protocol.Run], error) {
	if page == nil {
		return protocol.Page[protocol.Run]{}, runtimeContractViolation("list runs returned a nil page")
	}
	if len(page.Data) > limit {
		return protocol.Page[protocol.Run]{}, runtimeContractViolation("list runs returned %d rows for limit %d", len(page.Data), limit)
	}
	if err := pages.Advance(page.NextCursor); err != nil {
		return protocol.Page[protocol.Run]{}, runtimeContractViolation("list runs: %v", err)
	}
	for _, run := range page.Data {
		if query.SessionID != "" && run.SessionID != query.SessionID {
			return protocol.Page[protocol.Run]{}, runtimeContractViolation("list runs for session %q returned run %q from %q", query.SessionID, run.ID, run.SessionID)
		}
		if len(query.Statuses) != 0 && !slices.Contains(query.Statuses, run.Status) {
			return protocol.Page[protocol.Run]{}, runtimeContractViolation("list runs returned run %q with unrequested status %q", run.ID, run.Status)
		}
		if !query.IncludeDescendants && run.ParentRunID != "" {
			return protocol.Page[protocol.Run]{}, runtimeContractViolation("list root runs returned child %q", run.ID)
		}
	}
	if err := requireUniqueIdentities("list runs", page.Data, func(run protocol.Run) string { return run.ID }); err != nil {
		return protocol.Page[protocol.Run]{}, err
	}
	return *page, nil
}

package runtimebinding

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Connection) GetRun(ctx context.Context, target protocol.GetRunRequest) (*protocol.RunDetail, error) {
	if err := protocol.ValidateRunID(target.RunID); err != nil {
		return nil, fmt.Errorf("get run: %w", err)
	}
	value, err := c.client.GetRun(ctx, target)
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.Run.ID != target.RunID || value.Run.SessionID != target.SessionID || value.Run.HistoryID != target.HistoryID {
		return nil, runtimeContractViolation("get run returned a different target for %q", target.RunID)
	}
	return value, nil
}

func (c *Connection) ListRuns(ctx context.Context, query protocol.ListRunsRequest) (protocol.Page[protocol.Run], error) {
	if query.IncludeChildren {
		if err := c.requireFeature(protocol.FeatureChildRuns); err != nil {
			return protocol.Page[protocol.Run]{}, err
		}
	}
	page, err := c.runPage(ctx, query)
	if err != nil {
		return protocol.Page[protocol.Run]{}, classifyError(err)
	}
	pages := pagination.FromCursor(query.Cursor)
	if err := pages.Advance(page.NextCursor); err != nil {
		return protocol.Page[protocol.Run]{}, runtimeContractViolation("list runs: %v", err)
	}
	if err := requireUniqueIdentities("list runs", page.Data, func(run protocol.Run) string { return run.ID }); err != nil {
		return protocol.Page[protocol.Run]{}, err
	}
	return *page, nil
}

func (c *Connection) ReadSessionRuns(ctx context.Context, key protocol.SessionKey) ([]protocol.Run, error) {
	children := c.SupportsFeature(protocol.FeatureChildRuns)
	runs, err := catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.Run], error) {
		q.Limit = new(conversation.MaximumPageRows)
		return c.runPage(ctx, protocol.ListRunsRequest{
			SessionID: key.SessionID, HistoryID: key.HistoryID, IncludeChildren: children, PageQuery: q,
		})
	}, func(run protocol.Run) string { return run.ID })
	if err != nil {
		return nil, err
	}
	slices.Reverse(runs)
	return runs, nil
}

func (c *Connection) runPage(ctx context.Context, query protocol.ListRunsRequest) (*protocol.Page[protocol.Run], error) {
	page, err := c.client.ListRuns(ctx, query)
	if err != nil {
		return nil, err
	}
	if page == nil {
		return nil, runtimeContractViolation("list runs returned a nil page")
	}
	if query.Limit != nil && len(page.Data) > *query.Limit {
		return nil, runtimeContractViolation("list runs returned %d rows for limit %d", len(page.Data), *query.Limit)
	}
	for _, run := range page.Data {
		if query.SessionID != "" && run.SessionID != query.SessionID || query.HistoryID != "" && run.HistoryID != query.HistoryID {
			return nil, runtimeContractViolation("list runs returned run %q from a different session history", run.ID)
		}
		if len(query.Status) != 0 && !slices.Contains(query.Status, run.Status) {
			return nil, runtimeContractViolation("list runs returned run %q with unrequested status %q", run.ID, run.Status)
		}
		if !query.IncludeChildren && run.ParentRunID != "" {
			return nil, runtimeContractViolation("list root runs returned child %q", run.ID)
		}
	}
	return page, nil
}

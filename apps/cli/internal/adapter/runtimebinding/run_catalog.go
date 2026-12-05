package runtimebinding

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/pagination"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func (r *Connection) GetRun(ctx context.Context, runID string) (conversation.Run, error) {
	if err := protocol.ValidateRunID(runID); err != nil {
		return conversation.Run{}, fmt.Errorf("get run: %w", err)
	}
	value, err := r.client.GetRun(ctx, protocol.GetRunRequest{RunID: runID}, r.callOptions())
	if err != nil {
		return conversation.Run{}, classifyError(err)
	}
	if value == nil {
		return conversation.Run{}, runtimeContractViolation("get run returned nil")
	}
	projected, err := projectRun(*value)
	if err != nil {
		return conversation.Run{}, runtimeContractViolation("get run returned an invalid run: %v", err)
	}
	if projected.ID != runID {
		return conversation.Run{}, runtimeContractViolation("get run returned id %q for %q", projected.ID, runID)
	}
	return projected, nil
}

func (r *Connection) ListRuns(ctx context.Context, query conversation.RunQuery) (conversation.RunPage, error) {
	pages := pagination.FromCursor(query.Cursor)
	return r.listRuns(ctx, query, &pages)
}

func (r *Connection) listRuns(ctx context.Context, query conversation.RunQuery, pages *pagination.Traversal) (conversation.RunPage, error) {
	query.Cursor = pages.Cursor()
	if err := query.Validate(); err != nil {
		return conversation.RunPage{}, err
	}
	if query.IncludeDescendants {
		if err := r.requireFeature(protocol.FeatureChildRuns); err != nil {
			return conversation.RunPage{}, err
		}
	}
	limit := query.PageSize.Rows()
	statuses := slices.Clone(query.Statuses)
	if len(statuses) == 0 {
		statuses = nil
	}
	page, err := r.client.ListRuns(ctx, protocol.ListRunsRequest{
		SessionID: query.SessionID, Statuses: statuses, IncludeDescendants: query.IncludeDescendants,
		PageQuery: protocol.PageQuery{Cursor: query.Cursor, Limit: &limit},
	}, r.callOptions())
	if err != nil {
		return conversation.RunPage{}, classifyError(err)
	}
	return projectRunPage(page, query, limit, pages)
}

func (r *Connection) ReadSessionRuns(ctx context.Context, sessionID string) ([]conversation.Run, error) {
	query := conversation.RunQuery{
		SessionID:          sessionID,
		IncludeDescendants: r.SupportsFeature(protocol.FeatureChildRuns),
		PageSize:           conversation.MaximumPageSize(),
	}
	var result []conversation.Run
	var pages pagination.Traversal
	for {
		page, err := r.listRuns(ctx, query, &pages)
		if err != nil {
			return nil, err
		}
		result = append(result, page.Items...)
		if page.NextCursor == "" {
			slices.Reverse(result)
			return result, nil
		}
	}
}

func projectRunPage(page *protocol.Page[protocol.RunRef], query conversation.RunQuery, limit int, pages *pagination.Traversal) (conversation.RunPage, error) {
	if page == nil {
		return conversation.RunPage{}, runtimeContractViolation("list runs returned a nil page")
	}
	if len(page.Data) > limit {
		return conversation.RunPage{}, runtimeContractViolation("list runs returned %d rows for limit %d", len(page.Data), limit)
	}
	if err := pages.Advance(page.NextCursor); err != nil {
		return conversation.RunPage{}, runtimeContractViolation("list runs: %v", err)
	}
	projected := conversation.RunPage{Items: make([]conversation.Run, 0, len(page.Data)), NextCursor: page.NextCursor}
	for _, value := range page.Data {
		run, err := projectRun(value)
		if err != nil {
			return conversation.RunPage{}, runtimeContractViolation("list runs returned an invalid run: %v", err)
		}
		if query.SessionID != "" && run.SessionID != query.SessionID {
			return conversation.RunPage{}, runtimeContractViolation("list runs for session %q returned run %q from %q", query.SessionID, run.ID, run.SessionID)
		}
		if len(query.Statuses) != 0 && !slices.Contains(query.Statuses, run.Status) {
			return conversation.RunPage{}, runtimeContractViolation("list runs returned run %q with unrequested status %q", run.ID, run.Status)
		}
		if !query.IncludeDescendants && !run.Lineage.IsRoot() {
			return conversation.RunPage{}, runtimeContractViolation("list root runs returned child %q", run.ID)
		}
		projected.Items = append(projected.Items, run)
	}
	if err := projected.Validate(); err != nil {
		return conversation.RunPage{}, runtimeContractViolation("list runs returned an invalid projection: %v", err)
	}
	return projected, nil
}

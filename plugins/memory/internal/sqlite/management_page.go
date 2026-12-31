package sqlite

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

const (
	managementNamespace = "agentMemory.management"
	visibleMemoryTarget = `scope = ? AND project = ? AND status IN ('active','pending')`
	// Pending sorts ahead of active. Rejected tombstones are outside the visible set.
	managementOrder = `status DESC, pinned DESC, updated_at DESC, id DESC`
)

func (a *AgentMemoryStore) ListPage(ctx context.Context, scope agentmemory.Scope, project, cursor string, requested pagination.RequestedLimit) (pagination.Page[agentmemory.Item], error) {
	var empty pagination.Page[agentmemory.Item]
	limit, err := requested.Resolve(agentmemory.MaxManagementPageItems)
	if err != nil {
		return empty, err
	}
	filters := []string{scope.String(), project}
	key, err := pagination.Decode(cursor, managementNamespace, filters)
	if err != nil {
		return empty, err
	}
	query := `SELECT ` + agentMemoryItemColumns + ` FROM agent_memory_items WHERE ` + visibleMemoryTarget
	args := []any{scope.String(), project}
	var through string
	if len(key) > 0 {
		anchor, err := managementAnchor(key)
		if err != nil {
			return empty, err
		}
		through = key[4]
		query += ` AND (status, pinned, updated_at, id) < (?, ?, ?, ?) AND updated_at <= ?`
		args = append(args, anchor...)
	}
	query += ` ORDER BY ` + managementOrder + ` LIMIT ?`
	args = append(args, limit+1)
	var items []agentmemory.Item
	err = a.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		// Unpinning or approving a fact can move it past an earlier page.
		if len(key) == 0 {
			_, latest, err := a.visibleItems(ctx, scope, project)
			if err != nil {
				return err
			}
			through = strconv.FormatInt(latest, 10)
		}
		rows, err := a.db.Executor(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("sqlite: read memory page: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			item, err := scanItem(rows)
			if err != nil {
				return err
			}
			items = append(items, item)
		}
		return rows.Err()
	})
	if err != nil {
		return empty, err
	}
	return pagination.PageOf(items, limit, managementNamespace, filters, func(item agentmemory.Item) []string {
		return []string{
			item.Status().String(), strconv.FormatBool(item.Pinned()),
			strconv.FormatInt(item.UpdatedAt().UnixNano(), 10), item.ID().String(), through,
		}
	})
}

func managementAnchor(key []string) ([]any, error) {
	if len(key) != 5 || (key[0] != agentmemory.StatusActive.String() && key[0] != agentmemory.StatusPending.String()) {
		return nil, pagination.ErrInvalidCursor
	}
	pinned, err := strconv.ParseBool(key[1])
	if err != nil || strconv.FormatBool(pinned) != key[1] {
		return nil, pagination.ErrInvalidCursor
	}
	updated, err := strconv.ParseInt(key[2], 10, 64)
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	id, err := agentmemory.ParseItemID(key[3])
	if err != nil {
		return nil, pagination.ErrInvalidCursor
	}
	through, err := strconv.ParseInt(key[4], 10, 64)
	if err != nil || through < updated {
		return nil, pagination.ErrInvalidCursor
	}
	return []any{key[0], boolToInt(pinned), updated, id.String(), through}, nil
}

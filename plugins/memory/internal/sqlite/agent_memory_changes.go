package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
)

func (a *AgentMemoryStore) Get(ctx context.Context, id agentmemory.ItemID) (agentmemory.Item, bool, error) {
	return a.findItem(ctx, "id = ?", id.String())
}

func (a *AgentMemoryStore) ByContent(ctx context.Context, project, content string) (agentmemory.Item, bool, error) {
	return a.findItem(ctx, "project = ? AND digest = ?", project, contentDigest(content))
}

func (a *AgentMemoryStore) findItem(ctx context.Context, where string, args ...any) (agentmemory.Item, bool, error) {
	var item agentmemory.Item
	var found bool
	err := a.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		current, err := scanItem(a.db.Executor(ctx).QueryRowContext(ctx,
			`SELECT `+agentMemoryItemColumns+` FROM agent_memory_items WHERE `+where, args...))
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		item, found = current, true
		return nil
	})
	return item, found, err
}

func (a *AgentMemoryStore) AtCapacity(ctx context.Context, project string) (bool, error) {
	count, _, err := a.visibleItems(ctx, project)
	return count >= agentmemory.MaxVisiblePerTarget, err
}

func (a *AgentMemoryStore) Delete(ctx context.Context, item agentmemory.Item) error {
	result, err := a.db.Executor(ctx).ExecContext(ctx, `DELETE FROM agent_memory_items WHERE id = ? AND revision = ?`, item.ID().String(), item.Revision())
	if err != nil {
		return fmt.Errorf("sqlite: delete agent memory: %w", err)
	}
	return affectedOne(result, "delete", agentmemory.ErrNotFound)
}

func (a *AgentMemoryStore) Replace(ctx context.Context, item agentmemory.Item, previousRevision uint64) error {
	result, err := a.db.Executor(ctx).ExecContext(ctx, `
		UPDATE agent_memory_items
		SET content = ?1, digest = ?2, origin = ?, status = ?, pinned = ?,
			embedding_space = CASE WHEN digest <> ?2 THEN '' ELSE embedding_space END,
			embedding = CASE WHEN digest <> ?2 THEN x'' ELSE embedding END,
			updated_at = ?, revision = ?
		WHERE id = ? AND revision = ?`,
		item.Content(), contentDigest(item.Content()), item.Origin(), item.Status(), item.Pinned(),
		item.UpdatedAt().UnixNano(), item.Revision(), item.ID().String(), previousRevision)
	if err != nil {
		return fmt.Errorf("sqlite: replace agent memory item: %w", err)
	}
	if err := affectedOne(result, "replace", agentmemory.ErrNotFound); err != nil {
		return err
	}
	if item.Status() == agentmemory.StatusRejected {
		return a.pruneRejectedItems(ctx, item)
	}
	return nil
}

func (a *AgentMemoryStore) pruneRejectedItems(ctx context.Context, preserved agentmemory.Item) error {
	if _, err := a.db.Executor(ctx).ExecContext(ctx, `
		DELETE FROM agent_memory_items
		WHERE id IN (
			SELECT id FROM agent_memory_items
			WHERE project = ? AND status = 'rejected' AND id != ?
			ORDER BY updated_at DESC, id DESC
			LIMIT -1 OFFSET ?
		)`, preserved.Project(), preserved.ID().String(), agentmemory.MaxRejectedPerTarget-1); err != nil {
		return fmt.Errorf("sqlite: prune rejected agent memory items: %w", err)
	}
	return nil
}

func affectedOne(result sql.Result, op string, unchanged error) error {
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("sqlite: inspect agent memory %s: %w", op, err)
	}
	if n == 0 {
		return unchanged
	}
	return nil
}

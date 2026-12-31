package sqlite

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
)

func (a *AgentMemoryStore) publishItems(ctx context.Context, publication agentmemory.Publication) error {
	for item := range publication.Withdrawals() {
		if err := a.Delete(ctx, item); err != nil && !errors.Is(err, agentmemory.ErrNotFound) {
			return err
		}
	}
	project := publication.Project()
	count, _, err := a.visibleItems(ctx, project)
	if err != nil {
		return err
	}
	for content := range publication.Proposals() {
		if count == agentmemory.MaxVisiblePerTarget {
			break
		}
		item, err := agentmemory.NewProposal(coordination.NewItemID(), project, content, publication.State().UpdatedAt)
		if err != nil {
			return err
		}
		if err := a.Insert(ctx, item); errors.Is(err, agentmemory.ErrDuplicateContent) {
			continue
		} else if err != nil {
			return err
		}
		count++
	}
	return nil
}

func (a *AgentMemoryStore) CurationItems(ctx context.Context, project string) ([]agentmemory.Item, error) {
	if err := agentmemory.ValidateProject(project); err != nil {
		return nil, err
	}
	var items []agentmemory.Item
	err := a.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		rows, err := a.db.Executor(ctx).QueryContext(ctx,
			`SELECT `+agentMemoryItemColumns+` FROM agent_memory_items
			 WHERE `+visibleMemoryTarget+` AND origin = 'auto'
			 ORDER BY pinned DESC, updated_at DESC, id DESC LIMIT ?`, project, agentmemory.MaxVisiblePerTarget+1)
		if err != nil {
			return fmt.Errorf("sqlite: list memories for curation: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			item, err := scanItem(rows)
			if err != nil {
				return err
			}
			items = append(items, item)
		}
		if len(items) > agentmemory.MaxVisiblePerTarget {
			return errors.New("sqlite: agent memory target exceeds its visible limit")
		}
		return rows.Err()
	})
	return items, err
}

func (a *AgentMemoryStore) Insert(ctx context.Context, item agentmemory.Item) error {
	result, err := a.db.Executor(ctx).ExecContext(ctx,
		`INSERT INTO agent_memory_items(
			id, project, content, digest, origin, status, pinned, created_at, updated_at, revision
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(project, digest) DO NOTHING`,
		item.ID().String(), item.Project(), item.Content(), contentDigest(item.Content()),
		item.Origin(), item.Status(), item.Pinned(),
		item.CreatedAt().UnixNano(), item.UpdatedAt().UnixNano(), item.Revision())
	if err != nil {
		return fmt.Errorf("sqlite: insert agent memory item: %w", err)
	}
	return affectedOne(result, "insert", agentmemory.ErrDuplicateContent)
}

const agentMemoryItemColumns = `id, project, content, origin, status, pinned, created_at, updated_at, revision`

func scanItem(row interface{ Scan(...any) error }) (agentmemory.Item, error) {
	var snapshot agentmemory.ItemSnapshot
	var id string
	var createdAt, updatedAt int64
	if err := row.Scan(&id, &snapshot.Project, &snapshot.Content, &snapshot.Origin, &snapshot.Status,
		&snapshot.Pinned, &createdAt, &updatedAt, &snapshot.Revision); err != nil {
		return agentmemory.Item{}, fmt.Errorf("sqlite: scan agent memory item: %w", err)
	}
	var err error
	snapshot.ID, err = agentmemory.ParseItemID(id)
	if err != nil {
		return agentmemory.Item{}, fmt.Errorf("sqlite: decode agent memory item identity %q: %w", id, err)
	}
	snapshot.CreatedAt = time.Unix(0, createdAt)
	snapshot.UpdatedAt = time.Unix(0, updatedAt)
	item, err := agentmemory.RestoreItem(snapshot)
	if err != nil {
		return agentmemory.Item{}, fmt.Errorf("sqlite: decode invalid agent memory item %q: %w", id, err)
	}
	return item, nil
}

const activeMemoryTarget = `status = 'active' AND project IN ('', ?)`

func (a *AgentMemoryStore) ActiveItems(ctx context.Context, project string, pinnedOnly bool) ([]agentmemory.Item, error) {
	if err := agentmemory.ValidateProject(project); err != nil {
		return nil, err
	}
	query := `SELECT ` + agentMemoryItemColumns + ` FROM agent_memory_items WHERE ` + activeMemoryTarget
	if pinnedOnly {
		query += ` AND pinned = 1`
	}
	var items []agentmemory.Item
	err := a.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		rows, err := a.db.Executor(ctx).QueryContext(ctx, query+` LIMIT ?`, project, 2*agentmemory.MaxVisiblePerTarget+1)
		if err != nil {
			return fmt.Errorf("sqlite: list agent memory items for search: %w", err)
		}
		defer rows.Close()
		visibleByScope := make(map[agentmemory.Scope]int, 2)
		for rows.Next() {
			item, err := scanItem(rows)
			if err != nil {
				return err
			}
			visibleByScope[item.Scope()]++
			if visibleByScope[item.Scope()] > agentmemory.MaxVisiblePerTarget {
				return fmt.Errorf("sqlite: agent memory %s search target exceeds its complete-list bound", item.Scope())
			}
			items = append(items, item)
		}
		return rows.Err()
	})
	return items, err
}

func (a *AgentMemoryStore) visibleItems(ctx context.Context, project string) (count int, latest int64, err error) {
	err = a.db.Executor(ctx).QueryRowContext(ctx, `SELECT count(*), COALESCE(max(updated_at), 0)
		FROM agent_memory_items WHERE `+visibleMemoryTarget, project).Scan(&count, &latest)
	if err != nil {
		return 0, 0, fmt.Errorf("sqlite: read visible memory bounds: %w", err)
	}
	if count > agentmemory.MaxVisiblePerTarget {
		return 0, 0, fmt.Errorf("sqlite: agent memory target exceeds its complete-list bound of %d", agentmemory.MaxVisiblePerTarget)
	}
	return count, latest, nil
}

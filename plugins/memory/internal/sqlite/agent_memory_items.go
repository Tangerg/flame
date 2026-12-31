package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
)

func newMemoryItemID() agentmemory.ItemID {
	var entropy [agentmemory.ItemIDEntropyBytes]byte
	rand.Read(entropy[:])
	return agentmemory.NewItemID(entropy)
}

func (a *AgentMemoryStore) reconcileItems(ctx context.Context, publication agentmemory.Publication) error {
	project, now := publication.Project(), publication.State().UpdatedAt
	existing, err := a.GenerationItems(ctx, project)
	if err != nil {
		return err
	}
	plan, err := publication.Fold(existing)
	if err != nil {
		return fmt.Errorf("sqlite: plan agent memory fold: %w", err)
	}
	for _, id := range plan.PruneIDs {
		if _, err := a.db.Executor(ctx).ExecContext(ctx, `DELETE FROM agent_memory_items WHERE id = ?`, id.String()); err != nil {
			return fmt.Errorf("sqlite: prune agent memory item: %w", err)
		}
	}
	for _, content := range plan.InsertContents {
		id := newMemoryItemID()
		item, err := agentmemory.NewProposal(id, project, content, now)
		if err != nil {
			return err
		}
		if err := a.insertItem(ctx, item); err != nil {
			return err
		}
	}
	return nil
}

func (a *AgentMemoryStore) GenerationItems(ctx context.Context, project string) ([]agentmemory.Item, error) {
	var result []agentmemory.Item
	err := a.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		if err := agentmemory.ValidateProject(project); err != nil {
			return err
		}
		rows, err := a.db.Executor(ctx).QueryContext(ctx,
			`SELECT `+agentMemoryItemColumns+` FROM agent_memory_items
		 WHERE project = ?
		 LIMIT ?`, project, agentmemory.MaxVisiblePerTarget+agentmemory.MaxRejectedPerTarget+1)
		if err != nil {
			return fmt.Errorf("sqlite: list agent memory items: %w", err)
		}
		defer func() { _ = rows.Close() }()
		var items []agentmemory.Item
		for rows.Next() {
			item, scanErr := scanItem(rows)
			if scanErr != nil {
				return scanErr
			}
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("sqlite: iterate agent memory items: %w", err)
		}
		visible, rejected := 0, 0
		for _, item := range items {
			if item.Status() == agentmemory.StatusRejected {
				rejected++
			} else {
				visible++
			}
		}
		if visible > agentmemory.MaxVisiblePerTarget || rejected > agentmemory.MaxRejectedPerTarget {
			return errors.New("sqlite: agent memory target exceeds its lifecycle bounds")
		}
		result = items
		return nil
	})
	return result, err
}

func (a *AgentMemoryStore) insertItem(ctx context.Context, item agentmemory.Item) error {
	_, err := a.db.Executor(ctx).ExecContext(ctx,
		`INSERT INTO agent_memory_items(
			id, project, content, digest, origin, status, pinned, created_at, updated_at, revision
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID().String(), item.Project(), item.Content(), agentmemory.Digest(item.Content()),
		item.Origin(), item.Status(), item.Pinned(),
		item.CreatedAt().UnixNano(), item.UpdatedAt().UnixNano(), item.Revision())
	if err != nil {
		return fmt.Errorf("sqlite: insert agent memory item: %w", err)
	}
	return nil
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

func (a *AgentMemoryStore) Get(ctx context.Context, id agentmemory.ItemID) (agentmemory.Item, bool, error) {
	var storedItem agentmemory.Item
	var foundItem bool
	err := a.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		item, err := scanItem(a.db.Executor(ctx).QueryRowContext(ctx,
			`SELECT `+agentMemoryItemColumns+` FROM agent_memory_items WHERE id = ?`, id.String()))
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		storedItem, foundItem = item, true
		return nil
	})
	return storedItem, foundItem, err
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

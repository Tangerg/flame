package sqlite

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	corevector "github.com/Tangerg/scope/core/vector"
)

// A search uses one embedding space. Within it the vector depends only on
// the text, even if a fact has been edited since the search began.
func (a *AgentMemoryStore) Embeddings(ctx context.Context, project, space string) (map[string][]float32, error) {
	vectors := make(map[string][]float32)
	err := a.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		rows, err := a.db.Executor(ctx).QueryContext(ctx,
			`SELECT content, embedding FROM agent_memory_items WHERE `+activeMemoryTarget+` AND embedding_space = ?`,
			project, space)
		if err != nil {
			return fmt.Errorf("sqlite: read memory embeddings: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var text string
			var vector pluginstorage.Vector
			if err := rows.Scan(&text, &vector); err != nil {
				return fmt.Errorf("sqlite: scan memory embedding: %w", err)
			}
			if err := corevector.Coordinates[float32](vector).Validate(); err != nil {
				return fmt.Errorf("sqlite: invalid memory embedding: %w", err)
			}
			vectors[text] = vector
		}
		return rows.Err()
	})
	return vectors, err
}

// The text may change while the model is working. A pin alone keeps the vector valid.
func (a *AgentMemoryStore) SetEmbeddings(ctx context.Context, items []agentmemory.Item, space string, updates map[string][]float32) error {
	return a.db.RunInTx(ctx, func(ctx context.Context) error {
		db := a.db.Executor(ctx)
		for _, item := range items {
			vector, ok := updates[item.Content()]
			if !ok {
				continue
			}
			if _, err := db.ExecContext(ctx,
				`UPDATE agent_memory_items SET embedding_space = ?, embedding = ?
				 WHERE id = ? AND content = ?`,
				space, pluginstorage.Vector(vector), item.ID().String(), item.Content()); err != nil {
				return fmt.Errorf("sqlite: set agent memory embedding: %w", err)
			}
		}
		return nil
	})
}

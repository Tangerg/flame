package coordination

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	"github.com/samber/lo"
)

type ReadStore interface {
	ActiveItems(ctx context.Context, project string, pinnedOnly bool) ([]agentmemory.Item, error)
	Embeddings(ctx context.Context, project, space string) (map[string][]float32, error)
	SetEmbeddings(ctx context.Context, items []agentmemory.Item, space string, updates map[string][]float32) error
}

type Embeddings struct {
	Space   string
	Vectors [][]float32
}

// Embed returns one vector for each text, in order, from a single model.
type Embed func(context.Context, []string) (Embeddings, error)

// ErrNoEmbeddings means the user has no embedding model configured.
var ErrNoEmbeddings = errors.New("memory: no embedding model is chosen")

type ReadModel struct {
	store ReadStore
	embed Embed
}

func NewReadModel(store ReadStore, embed Embed) (*ReadModel, error) {
	if lo.IsNil(store) || embed == nil {
		return nil, errors.New("memory: read store and embeddings are required")
	}
	return &ReadModel{store: store, embed: embed}, nil
}

const recallTopK = 5

func (r *ReadModel) ContextItems(ctx context.Context, project, query string) (pinned, recalled []agentmemory.Item, err error) {
	items, err := r.store.ActiveItems(ctx, project, query == "")
	if err != nil {
		return nil, nil, err
	}
	others := items[:0]
	for _, item := range items {
		if item.Pinned() {
			pinned = append(pinned, item)
		} else {
			others = append(others, item)
		}
	}
	// The prefix stays stable when a note's edit time changes.
	slices.SortFunc(pinned, func(a, b agentmemory.Item) int { return strings.Compare(a.ID().String(), b.ID().String()) })
	recalled, err = r.rank(ctx, project, query, others, recallTopK)
	return pinned, recalled, err
}

func (r *ReadModel) Search(ctx context.Context, project, query string, topK int) ([]agentmemory.Item, error) {
	items, err := r.store.ActiveItems(ctx, project, false)
	if err != nil {
		return nil, err
	}
	return r.rank(ctx, project, query, items, topK)
}

func (r *ReadModel) rank(ctx context.Context, project, text string, items []agentmemory.Item, topK int) ([]agentmemory.Item, error) {
	if len(items) == 0 {
		return nil, nil
	}
	query := agentmemory.Query{Text: text}
	embedded, err := r.embed(ctx, []string{text})
	if err != nil {
		if !errors.Is(err, ErrNoEmbeddings) {
			warnSemanticDegraded(ctx, "embed search query", err)
		}
		return query.Rank(items, topK), nil
	}
	query.Vector = embedded.Vectors[0]
	query.Embeddings, err = r.store.Embeddings(ctx, project, embedded.Space)
	if err != nil {
		return nil, err
	}
	r.fillMissing(ctx, embedded.Space, query, items)
	return query.Rank(items, topK), nil
}

func (r *ReadModel) fillMissing(ctx context.Context, space string, query agentmemory.Query, items []agentmemory.Item) {
	// Preserve request order and embed shared user and project text once.
	updates := make(map[string][]float32)
	var missing []string
	for _, item := range items {
		text := item.Content()
		if _, queued := updates[text]; queued || len(query.Embeddings[text]) == len(query.Vector) {
			continue
		}
		updates[text] = nil
		missing = append(missing, text)
	}
	if len(missing) == 0 {
		return
	}
	embedded, err := r.embed(ctx, missing)
	if err == nil && (embedded.Space != space || len(embedded.Vectors[0]) != len(query.Vector)) {
		err = errors.New("the embedding model changed during the search")
	}
	if err != nil {
		warnSemanticDegraded(ctx, "embed search corpus", err)
		return
	}
	for i, text := range missing {
		updates[text] = embedded.Vectors[i]
	}
	maps.Copy(query.Embeddings, updates)
	if err := r.store.SetEmbeddings(ctx, items, space, updates); err != nil {
		warnSemanticDegraded(ctx, "cache corpus embeddings", err)
	}
}

func warnSemanticDegraded(ctx context.Context, stage string, err error) {
	slog.WarnContext(ctx, "memory: semantic search degraded", "stage", stage, "error", err)
}

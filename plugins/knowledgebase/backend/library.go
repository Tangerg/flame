package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/researchartifact"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	frameprocess "github.com/Tangerg/frame/sdk/go/process"
)

type embed func(context.Context, []string) (pluginsdk.TextEmbeddings, error)

const embeddingBatchChunks = 32

// Nothing is published before every vector has arrived, so even a lost answer is
// a definite end for whoever asked for them.
func embeddingFailure(err error) error {
	if refusal, refused := frame.RefusalOf(err); refused {
		return refusal
	}
	return fmt.Errorf("%w: %v", errEmbedding, err)
}

func hostEmbedding(host frame.Service) embed {
	return func(ctx context.Context, texts []string) (pluginsdk.TextEmbeddings, error) {
		return pluginsdk.EmbedTexts(ctx, host, texts)
	}
}

type artifactSources struct {
	methods   researchartifact.Methods
	providers []frameprocess.Import
}

type library struct {
	artifacts artifactSources
	store     *store
	embed     embed
}

func newLibrary(store *store, embed embed, artifacts artifactSources) (*library, error) {
	if store == nil || !store.db.Valid() || embed == nil {
		return nil, errors.New("knowledge base: store and embeddings are required")
	}
	return &library{store: store, embed: embed, artifacts: artifacts}, nil
}

func (l *library) importDocument(ctx context.Context, invocation frame.Invocation, input wire.ImportInput) (knowledge.Header, error) {
	return l.indexDocument(ctx, invocation, input.ExpectedRevision, func(context.Context) (knowledge.Draft, error) {
		return knowledge.NewDraft(input.Content)
	})
}

func (l *library) reindexDocument(ctx context.Context, invocation frame.Invocation, input wire.DocumentInput) (knowledge.Header, error) {
	return l.indexDocument(ctx, invocation, input.ExpectedRevision, func(ctx context.Context) (knowledge.Draft, error) {
		document, err := l.store.read(ctx, input.ID)
		if err != nil {
			return knowledge.Draft{}, err
		}
		return document.PrepareReindex(input.ExpectedRevision)
	})
}

func (l *library) indexDocument(ctx context.Context, invocation frame.Invocation, expected int64, draft func(context.Context) (knowledge.Draft, error)) (knowledge.Header, error) {
	return pluginstorage.InvokeAfter(ctx, l.store.db, invocation, classify, func(ctx context.Context) (knowledge.IndexedDraft, error) {
		prepared, err := draft(ctx)
		if err != nil {
			return knowledge.IndexedDraft{}, err
		}
		return l.indexDraft(ctx, prepared, expected)
	}, func(ctx context.Context, indexed knowledge.IndexedDraft) (pluginstorage.CommandPlan[knowledge.Header], error) {
		return l.store.prepareReplacement(ctx, expected, indexed)
	})
}

func (l *library) indexDraft(ctx context.Context, draft knowledge.Draft, expected int64) (knowledge.IndexedDraft, error) {
	current, err := l.store.indexTarget(ctx, draft.Content().ID, expected)
	if err != nil {
		return knowledge.IndexedDraft{}, err
	}
	if err := current.CheckDraftReplacement(expected, draft); err != nil {
		return knowledge.IndexedDraft{}, err
	}
	texts := draft.Texts()
	vectors := make([][]float32, 0, len(texts))
	var space string
	for batch := range slices.Chunk(texts, embeddingBatchChunks) {
		result, err := l.embed(ctx, batch)
		if err != nil {
			return knowledge.IndexedDraft{}, embeddingFailure(err)
		}
		if space != "" && result.Space != space {
			return knowledge.IndexedDraft{}, knowledge.ErrEmbeddingSpace
		}
		space = result.Space
		vectors = append(vectors, result.Vectors...)
	}
	return draft.Index(space, vectors)
}

func (l *library) read(ctx context.Context, input wire.ReadInput) (wire.DocumentRead, error) {
	source, err := l.store.readSource(ctx, input.Project, input.ID, input.Revision)
	if err != nil {
		return wire.DocumentRead{}, err
	}
	text := source.Content().Text
	pages := knowledge.SourcePages(text)
	result := wire.DocumentRead{Document: source.Header(), Page: input.Page, Pages: len(pages)}
	if input.Range != nil {
		if input.Page != 0 {
			return wire.DocumentRead{}, errReadSelection
		}
		excerpt, found := input.Range.Excerpt(text)
		if !found {
			return wire.DocumentRead{}, errReadSelection
		}
		result.Page = input.Range.Page
		result.Text = excerpt
	} else if input.Page < 0 || input.Page > len(pages) {
		return wire.DocumentRead{}, knowledge.ErrNotFound
	} else if input.Page != 0 {
		result.Text = pages[input.Page-1]
	}
	if result.Page != 0 {
		result.PageLines = strings.Count(pages[result.Page-1], "\n") + 1
	}
	return result, nil
}

func (l *library) readForModel(ctx context.Context, project string, input wire.ToolReadInput) (wire.DocumentRead, error) {
	const maxModelReadRunes = 16 * 1024
	result, err := l.read(ctx, wire.ReadInput{Project: project, ReadSelection: wire.ReadSelection(input)})
	if err == nil && utf8.RuneCountInString(result.Text) > maxModelReadRunes {
		return wire.DocumentRead{}, fmt.Errorf("%w: page %d has %d lines; select a line range of at most %d characters", errReadLimit, result.Page, result.PageLines, maxModelReadRunes)
	}
	return result, err
}

func (l *library) search(ctx context.Context, input wire.SearchInput) ([]knowledge.Match, error) {
	if strings.TrimSpace(input.Query) == "" || utf8.RuneCountInString(input.Query) > knowledge.MaxQueryRunes || input.Limit < 1 || input.Limit > knowledge.MaxResults {
		return nil, errInvalidSearch
	}
	documents, err := l.store.indexedDocuments(ctx, input.Project)
	if err != nil {
		return nil, err
	}
	return l.rank(ctx, documents, input.Query, input.Limit)
}

func (l *library) rank(ctx context.Context, documents []knowledge.IndexedDocument, query string, limit int) ([]knowledge.Match, error) {
	matches := []knowledge.Match{}
	if len(documents) == 0 {
		return matches, nil
	}
	result, err := l.embed(ctx, []string{query})
	if err != nil {
		return nil, embeddingFailure(err)
	}
	for _, document := range documents {
		found, err := document.Search(result.Space, result.Vectors[0])
		if err != nil {
			return nil, err
		}
		matches = append(matches, found...)
	}
	return knowledge.Rank(matches, limit), nil
}

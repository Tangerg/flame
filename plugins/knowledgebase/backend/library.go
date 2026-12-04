package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type embed func(context.Context, []string) (pluginsdk.TextEmbeddings, error)
type resolveEmbedding func(context.Context) (embed, error)

const embeddingBatchChunks = 32

func remoteEmbedding(ctx context.Context) (embed, error) {
	ref, err := pluginmcp.CallbackFromContext(ctx)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, texts []string) (pluginsdk.TextEmbeddings, error) {
		return pluginsdk.CallTextEmbedding(ctx, ref, pluginmcp.NewCommandID(), texts)
	}, nil
}

type library struct {
	bindingsMu sync.RWMutex
	bindings   map[string]map[string]pluginmcp.SetupBinding
	store      *store
	resolve    resolveEmbedding
}

func newLibrary(store *store, resolve resolveEmbedding) (*library, error) {
	if store == nil || !store.db.Valid() || resolve == nil {
		return nil, errors.New("knowledge base: store and embedding resolver are required")
	}
	return &library{store: store, resolve: resolve}, nil
}

func (l *library) importDocument(ctx context.Context, method, id string, admitted framevalue.JSON) (knowledge.Header, error) {
	return l.indexDocument(ctx, method, id, admitted, func(context.Context) (knowledge.Draft, int64, error) {
		var input wire.ImportInput
		if err := admitted.Decode(&input); err != nil {
			return knowledge.Draft{}, 0, err
		}
		draft, err := knowledge.NewDraft(input.Content)
		return draft, input.ExpectedRevision, err
	})
}

func (l *library) reindexDocument(ctx context.Context, method, id string, admitted framevalue.JSON) (knowledge.Header, error) {
	return l.indexDocument(ctx, method, id, admitted, func(ctx context.Context) (knowledge.Draft, int64, error) {
		var input wire.DocumentInput
		if err := admitted.Decode(&input); err != nil {
			return knowledge.Draft{}, 0, err
		}
		document, err := l.store.read(ctx, input.ID)
		if err != nil {
			return knowledge.Draft{}, 0, err
		}
		draft, err := document.PrepareReindex(input.ExpectedRevision)
		return draft, input.ExpectedRevision, err
	})
}

func (l *library) indexDocument(ctx context.Context, method, id string, admitted framevalue.JSON, prepare func(context.Context) (knowledge.Draft, int64, error)) (knowledge.Header, error) {
	var embedDocument embed
	prepared, original, err := pluginstorage.AdmitCommand(ctx, l.store.db, method, id, admitted, func(ctx context.Context) error {
		var err error
		embedDocument, err = l.resolve(ctx)
		return err
	})
	if err != nil {
		return knowledge.Header{}, err
	}
	if prepared == nil {
		return pluginmcp.DecodeReply[knowledge.Header](original)
	}
	if !prepared.NewlyAdmitted() {
		return knowledge.Header{}, pluginstorage.ErrCommandUnconfirmed
	}
	var indexed knowledge.IndexedDraft
	draft, expectedRevision, err := prepare(ctx)
	if err == nil {
		indexed, err = l.indexDraft(ctx, draft, expectedRevision, embedDocument)
	}
	return pluginstorage.CompleteCommand(ctx, prepared, classify, func(ctx context.Context) (pluginstorage.CommandPlan[knowledge.Header], error) {
		if err != nil {
			return pluginstorage.CommandPlan[knowledge.Header]{}, err
		}
		return l.store.prepareReplacement(ctx, expectedRevision, indexed)
	})
}

func (l *library) indexDraft(ctx context.Context, draft knowledge.Draft, expected int64, embedDocument embed) (knowledge.IndexedDraft, error) {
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
		result, err := embedDocument(ctx, batch)
		if err != nil {
			return knowledge.IndexedDraft{}, err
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
	pages := knowledge.SourcePages(source.Text)
	result := wire.DocumentRead{Document: source.Header, Page: input.Page, Pages: len(pages)}
	if input.Range != nil {
		if input.Page != 0 {
			return wire.DocumentRead{}, errReadSelection
		}
		excerpt, found := input.Range.Excerpt(source.Text)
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
		return wire.DocumentRead{}, fmt.Errorf("%w: page %d has %d lines; request a range of up to %d Unicode code points", errReadLimit, result.Page, result.PageLines, maxModelReadRunes)
	}
	return result, err
}

func (l *library) list(ctx context.Context, input wire.ListInput) ([]knowledge.Summary, error) {
	documents, err := l.visible(ctx, input.Project)
	if err != nil {
		return nil, err
	}
	summaries := make([]knowledge.Summary, len(documents))
	for i, document := range documents {
		summaries[i] = document.Summary()
	}
	return summaries, nil
}

func (l *library) visible(ctx context.Context, project string) ([]knowledge.Document, error) {
	if _, err := identity.ParseOptionalProject(project); err != nil {
		return nil, errInvalidProject
	}
	documents, err := l.store.documents(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(documents, func(document knowledge.Document) bool { return !document.VisibleIn(project) }), nil
}

func (l *library) search(ctx context.Context, input wire.SearchInput) ([]knowledge.Match, error) {
	if strings.TrimSpace(input.Query) == "" || utf8.RuneCountInString(input.Query) > knowledge.MaxQueryRunes || input.Limit < 1 || input.Limit > knowledge.MaxResults {
		return nil, errInvalidSearch
	}
	documents, err := l.visible(ctx, input.Project)
	if err != nil {
		return nil, err
	}
	if len(documents) == 0 {
		return []knowledge.Match{}, nil
	}
	embed, err := l.resolve(ctx)
	if err != nil {
		return nil, err
	}
	result, err := embed(ctx, []string{input.Query})
	if err != nil {
		return nil, err
	}
	if len(result.Vectors) != 1 {
		return nil, knowledge.ErrInvalidIndex
	}
	matches := make([]knowledge.Match, 0)
	for _, document := range documents {
		found, err := document.Search(result.Space, result.Vectors[0])
		if err != nil {
			return nil, err
		}
		matches = append(matches, found...)
	}
	return knowledge.Rank(matches, input.Limit), nil
}

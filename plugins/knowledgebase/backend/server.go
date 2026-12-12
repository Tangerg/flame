package main

import (
	"cmp"
	"context"
	json "encoding/json/v2"
	"errors"
	"strings"

	"github.com/Tangerg/flame/plugins/knowledgebase/contracts/quotes"
	"github.com/Tangerg/flame/plugins/knowledgebase/contracts/researchartifact"
	rpc "github.com/Tangerg/flame/plugins/knowledgebase/internal/contract"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/core/tool"
)

const (
	searchTool        = "search"
	listDocumentsTool = "list_documents"
	readDocumentTool  = "read_document"
	readTableTool     = "read_table"
	readResearchTool  = "read_research"
)

const toolSummary = "Search and read the user's imported documents and reviewed research."

const (
	searchDescription = "Search imported documents in the knowledge base for passages that answer a question.\n\n" +
		"Covers the shared library and the current project. Each match gives the passage, its document id and revision, where it starts and a similarity score. A match may not answer the question; read around it with knowledgebase_read_document before relying on it."

	listDocumentsDescription = "List the documents in the knowledge base.\n\n" +
		"Covers the shared library and the current project. Each entry gives the id, title, source and revision, and for a PDF the pages without readable text."

	readDocumentDescription = "Read an imported document's overview, a page or a range of lines.\n\n" +
		"With only id, the result is an overview with the page count and any PDF pages without readable text. Set page for a whole page or range for some of its lines. Pages, lines and columns start at 1. Selections over 16,384 characters are refused; read long pages in line ranges. Read fixed-layout tables with knowledgebase_read_table."

	readTableDescription = "Read a fixed-layout table in a document as rows of cells.\n\n" +
		"First find the header and row lines with knowledgebase_read_document, then pass the same id and revision. Each cell gives its columns on its source line; rows that do not align with the header and ranges without text are reported as gaps. A table spans at most 256 lines and 16 columns. Check values from scanned pages against the page before citing them."

	readResearchDescription = "Inspect the method, accepted claims and cited evidence of a reviewed research report.\n\n" +
		"Use it when the user points to reviewed research in the current project. state is current or recheck; recheck means a cited source or the report changed after review, so verify the marked claims and passages before relying on them. If a cited source is gone, the title and method are omitted."
)

const defaultModelPassages = 4

const contextContribution = "knowledgebase-context"

func newUnit(store *store) (backend.Unit, error) {
	if store == nil {
		return backend.Unit{}, errors.New("knowledge base: store is required")
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	contextContract, err := pluginsdk.ModelContextContract()
	if err != nil {
		return backend.Unit{}, err
	}
	artifacts, _, err := researchartifact.Contract()
	if err != nil {
		return backend.Unit{}, err
	}
	comparison, _, err := quotes.Contract()
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name: "knowledgebase",
		Contributions: map[string]*plugincontract.Capability{
			contribution:        contracts.Capability,
			contextContribution: contextContract,
		},
		Requirements: map[string]*plugincontract.Capability{
			requirementSlot(researchArtifacts): artifacts,
			requirementSlot(quotes.Export):     comparison,
		},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			library, err := newLibrary(store, hostEmbedding(setup.Host), setup.Requirements)
			if err != nil {
				return backend.Prepared{}, err
			}
			operations, err := library.operations(contracts)
			if err != nil {
				return backend.Prepared{}, err
			}
			contextMethod, err := pluginsdk.ModelContextMethod()
			if err != nil {
				return backend.Prepared{}, err
			}
			recall, err := contextMethod.ImplementQuery(func(ctx context.Context, input pluginsdk.ModelContextRequest) (pluginsdk.ModelContextResult, error) {
				result, err := library.contribute(ctx, input)
				return result, pluginsdk.Refuse(err, classify)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			tools, err := knowledgeTools(library)
			if err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: operations, contextContribution: {recall}},
				ToolSummary:   toolSummary,
				Tools:         tools,
				Receipts:      pluginstorage.Receipts(store.db),
			}, nil
		},
	}, nil
}

func query[Input, Output any](method frame.TypedMethod[Input, Output], read func(context.Context, Input) (Output, error)) (frame.Implementation, error) {
	return method.ImplementQuery(func(ctx context.Context, input Input) (Output, error) {
		output, err := read(ctx, input)
		return output, pluginsdk.Refuse(err, classify)
	})
}

func command[Input, Output any](method frame.TypedMethod[Input, Output], run func(context.Context, frame.Invocation, Input) (Output, error)) (frame.Implementation, error) {
	return method.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, input Input) (Output, error) {
		output, err := run(ctx, invocation, input)
		return output, pluginsdk.Refuse(err, classify)
	})
}

func (l *library) operations(contracts rpc.Contracts) ([]frame.Implementation, error) {
	implementations := []frame.Implementation{}
	var failures []error
	add := func(implementation frame.Implementation, err error) {
		implementations = append(implementations, implementation)
		failures = append(failures, err)
	}
	add(command(contracts.AcceptWork, l.acceptWork))
	add(query(contracts.ReadWork, l.readWork))
	add(query(contracts.ListWork, l.store.listWork))
	add(pluginstorage.CommandImplementation(l.store.db, contracts.Move, classify, func(ctx context.Context, input wire.MoveInput) (pluginstorage.CommandPlan[knowledge.Header], error) {
		if err := requireHuman(ctx); err != nil {
			return pluginstorage.CommandPlan[knowledge.Header]{}, err
		}
		return l.store.prepareMove(ctx, input)
	}))
	add(pluginstorage.CommandImplementation(l.store.db, contracts.AcceptClaim, classify, l.store.acceptClaim))
	add(query(contracts.ReadClaim, l.store.readClaim))
	add(query(contracts.ListClaims, l.store.listClaims))
	add(command(contracts.Import, func(ctx context.Context, invocation frame.Invocation, _ wire.ImportInput) (knowledge.Header, error) {
		return l.importDocument(ctx, invocation.Member(), invocation.CommandID(), invocation.Input())
	}))
	add(command(contracts.ImportPDF, l.importPDF))
	add(command(contracts.CorrectPDF, l.correctPDF))
	add(command(contracts.Reindex, func(ctx context.Context, invocation frame.Invocation, _ wire.DocumentInput) (knowledge.Header, error) {
		return l.reindexDocument(ctx, invocation.Member(), invocation.CommandID(), invocation.Input())
	}))
	add(pluginstorage.CommandImplementation(l.store.db, contracts.Delete, classify, func(ctx context.Context, input wire.DocumentInput) (pluginstorage.CommandPlan[bool], error) {
		return l.store.prepareDeletion(ctx, input.ID, input.ExpectedRevision)
	}))
	add(query(contracts.List, func(ctx context.Context, input wire.ListInput) ([]knowledge.Summary, error) {
		return l.store.summaries(ctx, input.Project)
	}))
	add(query(contracts.Read, l.read))
	add(query(contracts.ReadTable, l.readTable))
	add(query(contracts.CompareQuotes, l.compareQuotes))
	add(query(contracts.Search, l.search))
	return implementations, errors.Join(failures...)
}

// The model reads only the documents of the Project its Run captured.
func knowledgeTools(library *library) ([]tool.Tool, error) {
	search, err := pluginsdk.NewTool(pluginsdk.ToolConfig{Name: searchTool, Title: "Search the knowledge base", Description: searchDescription, Effect: tool.EffectSafe}, func(ctx context.Context, input wire.ToolSearchInput) ([]knowledge.Match, error) {
		project, err := runProject(ctx)
		if err != nil {
			return nil, err
		}
		return modelResult(library.search(ctx, wire.SearchInput{Query: input.Query, Limit: cmp.Or(input.Limit, defaultModelPassages), Project: project}))
	})
	if err != nil {
		return nil, err
	}
	list, err := pluginsdk.NewTool(pluginsdk.ToolConfig{Name: listDocumentsTool, Title: "List knowledge base documents", Description: listDocumentsDescription, Effect: tool.EffectSafe}, func(ctx context.Context, _ struct{}) ([]knowledge.Summary, error) {
		project, err := runProject(ctx)
		if err != nil {
			return nil, err
		}
		return library.store.summaries(ctx, project)
	})
	if err != nil {
		return nil, err
	}
	read, err := pluginsdk.NewTool(pluginsdk.ToolConfig{Name: readDocumentTool, Title: "Read a knowledge base document", Description: readDocumentDescription, Effect: tool.EffectSafe}, func(ctx context.Context, input wire.ToolReadInput) (wire.DocumentRead, error) {
		project, err := runProject(ctx)
		if err != nil {
			return wire.DocumentRead{}, err
		}
		return modelResult(library.readForModel(ctx, project, input))
	})
	if err != nil {
		return nil, err
	}
	table, err := pluginsdk.NewTool(pluginsdk.ToolConfig{Name: readTableTool, Title: "Read a document table", Description: readTableDescription, Effect: tool.EffectSafe}, func(ctx context.Context, input wire.ToolTableInput) (wire.TableRead, error) {
		project, err := runProject(ctx)
		if err != nil {
			return wire.TableRead{}, err
		}
		return modelResult(library.readTable(ctx, wire.TableInput{Project: project, ID: input.ID, Revision: input.Revision, TableSelection: knowledge.TableSelection{Header: input.Header, Ranges: input.Ranges}}))
	})
	if err != nil {
		return nil, err
	}
	work, err := pluginsdk.NewTool(pluginsdk.ToolConfig{Name: readResearchTool, Title: "Read reviewed research", Description: readResearchDescription, Effect: tool.EffectSafe}, func(ctx context.Context, input wire.ToolWorkInput) (wire.WorkView, error) {
		project, err := runProject(ctx)
		if err != nil {
			return wire.WorkView{}, err
		}
		return modelResult(library.readWork(ctx, wire.WorkRead{Project: project, WorkSelection: wire.WorkSelection(input)}))
	})
	if err != nil {
		return nil, err
	}
	return []tool.Tool{search, list, read, table, work}, nil
}

func requireHuman(ctx context.Context) error {
	invocation, ok := framecall.InvocationFrom(ctx)
	if !ok {
		return errors.New("knowledge base: the call has no invocation")
	}
	if invocation.Origin != extension.Human {
		return errHumanRequired
	}
	return nil
}

func runProject(ctx context.Context) (string, error) {
	captured, err := pluginsdk.ToolContextFromContext(ctx)
	return captured.Project, err
}

func modelResult[T any](value T, err error) (T, error) {
	if _, refused := classify(err); err == nil || !refused {
		return value, err
	}
	return value, tool.FailureFromCause(tool.FailureKindRejected, err)
}

func (l *library) contribute(ctx context.Context, input pluginsdk.ModelContextRequest) (pluginsdk.ModelContextResult, error) {
	if err := input.Validate(); err != nil {
		return pluginsdk.ModelContextResult{}, err
	}
	if input.Use != flamemodel.Interaction || input.UserMessage == nil || strings.TrimSpace(input.UserMessage.Text()) == "" {
		return pluginsdk.ModelContextResult{Content: []content.Block{}}, nil
	}
	query := input.UserMessage.Text()
	runes := []rune(query)
	query = string(runes[max(0, len(runes)-knowledge.MaxQueryRunes):])
	matches, err := l.search(ctx, wire.SearchInput{Query: query, Limit: defaultModelPassages, Project: input.Project})
	if err != nil {
		return pluginsdk.ModelContextResult{}, err
	}
	if len(matches) == 0 {
		return pluginsdk.ModelContextResult{Content: []content.Block{}}, nil
	}
	encoded, err := json.Marshal(matches)
	if err != nil {
		return pluginsdk.ModelContextResult{}, err
	}
	material := content.Block{Kind: content.Text, Text: "Passages from the user's documents that may help with this message, as JSON with each passage's document id, revision and start position. Read around a passage with knowledgebase_read_document before relying on it.\n" + string(encoded)}
	return pluginsdk.ModelContextResult{Content: []content.Block{material}}, nil
}

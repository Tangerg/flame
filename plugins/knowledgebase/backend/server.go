package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	flamemodel "github.com/Tangerg/flame/packages/go-sdk/model"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/packages/go-sdk/plugin/sqlite"
	rpc "github.com/Tangerg/flame/plugins/knowledgebase/internal/contract"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/core/tool"
)

const (
	searchKnowledgeTool = "search_knowledge"
	listDocumentsTool   = "list_knowledge_documents"
	readDocumentTool    = "read_knowledge_document"
)

const modelContextPassages = 4

func newServer(library *library) (*sdk.Server, error) {
	if library == nil {
		return nil, errors.New("knowledge base: library is required")
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		return nil, err
	}
	contextMethod, err := pluginsdk.ModelContextMethod()
	if err != nil {
		return nil, err
	}
	contextContract, err := pluginsdk.ModelContextContract()
	if err != nil {
		return nil, err
	}
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.knowledgebase", Version: "1.0.0"}, nil)
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return nil, err
	}
	tools, err := knowledgeTools(library, contracts)
	if err != nil {
		return nil, err
	}
	if err := pluginsdk.RegisterTools(server, tools...); err != nil {
		return nil, err
	}
	if err := errors.Join(
		backend.OnSetup(func(_ context.Context, setup pluginmcp.Setup) (io.Closer, error) {
			library.captureBindings(setup)
			return nil, nil
		}),
		pluginstorage.RegisterReceipts(backend, library.store.db),
		contracts.AcceptWork.RegisterServer(backend, nil, library.acceptWork),
		contracts.ReadWork.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.WorkRead]) (wire.WorkView, error) {
			return library.readWork(ctx, command.Input)
		}),
		contracts.ListWork.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ProjectScope]) ([]wire.WorkReceipt, error) {
			return library.store.listWork(ctx, command.Input)
		}),
		pluginstorage.RegisterCommand(backend, library.store.db, contracts.Move, classify, func(ctx context.Context, _ *sdk.ServerSession, input wire.MoveInput) (pluginstorage.CommandPlan[knowledge.Header], error) {
			if err := requireHuman(ctx); err != nil {
				return pluginstorage.CommandPlan[knowledge.Header]{}, err
			}
			return library.store.prepareMove(ctx, input)
		}),
		pluginstorage.RegisterCommand(backend, library.store.db, contracts.AcceptClaim, classify, func(ctx context.Context, _ *sdk.ServerSession, input wire.ClaimAcceptInput) (pluginstorage.CommandPlan[wire.ClaimReceipt], error) {
			return library.store.acceptClaim(ctx, input)
		}),
		contracts.ReadClaim.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ClaimReadInput]) (wire.ClaimRead, error) {
			return library.store.readClaim(ctx, command.Input)
		}),
		contracts.ListClaims.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ProjectScope]) ([]wire.ClaimSummary, error) {
			return library.store.listClaims(ctx, command.Input)
		}),
		contracts.Import.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ImportInput]) (knowledge.Header, error) {
			input, err := command.RequestInput()
			if err != nil {
				return knowledge.Header{}, err
			}
			return library.importDocument(ctx, contracts.Import.Name(), string(command.ID), input)
		}),
		contracts.ImportPDF.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ImportPDFInput]) (knowledge.Header, error) {
			return library.importPDF(ctx, command)
		}),
		contracts.CorrectPDF.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.CorrectPDFInput]) (knowledge.Header, error) {
			return library.correctPDF(ctx, command)
		}),
		contracts.Reindex.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.DocumentInput]) (knowledge.Header, error) {
			input, err := command.RequestInput()
			if err != nil {
				return knowledge.Header{}, err
			}
			return library.reindexDocument(ctx, contracts.Reindex.Name(), string(command.ID), input)
		}),
		pluginstorage.RegisterCommand(backend, library.store.db, contracts.Delete, classify, func(ctx context.Context, _ *sdk.ServerSession, input wire.DocumentInput) (pluginstorage.CommandPlan[bool], error) {
			return library.store.prepareDeletion(ctx, input.ID, input.ExpectedRevision)
		}),
		contracts.List.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ListInput]) ([]knowledge.Summary, error) {
			return library.list(ctx, command.Input)
		}),
		contracts.Read.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.ReadInput]) (wire.DocumentRead, error) {
			return library.read(ctx, command.Input)
		}),
		contracts.ReadTable.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.TableInput]) (wire.TableRead, error) {
			return library.readTable(ctx, command.Input)
		}),
		contracts.CompareQuotes.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.QuoteComparisonInput]) (wire.QuoteComparison, error) {
			return library.compareQuotes(ctx, command.Input)
		}),
		contracts.Search.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[wire.SearchInput]) ([]knowledge.Match, error) {
			return library.search(ctx, command.Input)
		}),
		contextMethod.RegisterServer(backend, classify, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[pluginsdk.ModelContextRequest]) (pluginsdk.ModelContextResult, error) {
			return library.contribute(ctx, command.Input)
		}),
		backend.BindCapability("knowledgebase", contracts.Capability),
		backend.BindCapability("context", contextContract),
	); err != nil {
		return nil, err
	}
	if err := backend.Publish(); err != nil {
		return nil, err
	}
	return server, nil
}

// The model reads only the documents of the Project its Run captured.
func knowledgeTools(library *library, contracts rpc.Contracts) ([]tool.Tool, error) {
	search, err := tool.NewFunc(tool.FuncConfig{Name: searchKnowledgeTool, Description: contracts.Search.Descriptor().Description, Effect: tool.EffectSafe}, func(ctx context.Context, input wire.ToolSearchInput) ([]knowledge.Match, error) {
		project, err := runProject(ctx)
		if err != nil {
			return nil, err
		}
		return modelResult(library.search(ctx, wire.SearchInput{Query: input.Query, Limit: input.Limit, Project: project}))
	})
	if err != nil {
		return nil, err
	}
	list, err := tool.NewFunc(tool.FuncConfig{Name: listDocumentsTool, Description: contracts.List.Descriptor().Description, Effect: tool.EffectSafe}, func(ctx context.Context, _ struct{}) ([]knowledge.Summary, error) {
		project, err := runProject(ctx)
		if err != nil {
			return nil, err
		}
		return library.list(ctx, wire.ListInput{Project: project})
	})
	if err != nil {
		return nil, err
	}
	read, err := tool.NewFunc(tool.FuncConfig{Name: readDocumentTool, Description: contracts.Read.Descriptor().Description, Effect: tool.EffectSafe}, func(ctx context.Context, input wire.ToolReadInput) (wire.DocumentRead, error) {
		project, err := runProject(ctx)
		if err != nil {
			return wire.DocumentRead{}, err
		}
		return modelResult(library.readForModel(ctx, project, input))
	})
	if err != nil {
		return nil, err
	}
	table, err := tool.NewFunc(tool.FuncConfig{Name: "read_knowledge_table", Description: contracts.ReadTable.Descriptor().Description, Effect: tool.EffectSafe}, func(ctx context.Context, input wire.ToolTableInput) (wire.TableRead, error) {
		project, err := runProject(ctx)
		if err != nil {
			return wire.TableRead{}, err
		}
		return modelResult(library.readTable(ctx, wire.TableInput{Project: project, ToolTableInput: input}))
	})
	if err != nil {
		return nil, err
	}
	work, err := tool.NewFunc(tool.FuncConfig{Name: "read_research_work", Description: contracts.ReadWork.Descriptor().Description, Effect: tool.EffectSafe}, func(ctx context.Context, input wire.WorkSelection) (wire.WorkView, error) {
		project, err := runProject(ctx)
		if err != nil {
			return wire.WorkView{}, err
		}
		return modelResult(library.readWork(ctx, wire.WorkRead{Project: project, WorkSelection: input}))
	})
	if err != nil {
		return nil, err
	}
	return []tool.Tool{search, list, read, table, work}, nil
}

func requireHuman(ctx context.Context) error {
	invocation, err := pluginmcp.InvocationFromContext(ctx)
	if err != nil {
		return err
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
	matches, err := l.search(ctx, wire.SearchInput{Query: query, Limit: modelContextPassages, Project: input.Project})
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
	material := content.Block{Kind: content.Text, Text: "Retrieved document excerpts follow as JSON with each source's document.id, document.revision and start position.\n" + string(encoded)}
	return pluginsdk.ModelContextResult{Content: []content.Block{material}}, nil
}

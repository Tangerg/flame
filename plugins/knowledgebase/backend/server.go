package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"strings"

	rpc "github.com/Tangerg/flame/plugins/knowledgebase/internal/contract"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	sdk "github.com/Tangerg/go-sdk/mcp"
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

const serverInstructions = "Search and read the user's imported documents and reviewed research."

const (
	searchDescription = "Search the user's imported documents for passages relevant to a question.\n\n" +
		"Covers the shared library and the current Project's documents. Each result gives the passage text, its document id and revision, the page, line and column where it starts, and a similarity score. A match is not proof that the passage answers the question, so read around it with knowledgebase_read_document before relying on it. Use knowledgebase_list_documents to see which documents exist."

	listDocumentsDescription = "List the documents in the knowledge base with their ids and revisions.\n\n" +
		"Covers the shared library and the current Project's documents. Each entry gives the title, source and revision, and for a PDF the pages that still lack readable text. Use knowledgebase_search to find passages by topic and knowledgebase_read_document to open a document."

	readDocumentDescription = "Read a document's overview, one page, or a range of lines.\n\n" +
		"Pass the id from knowledgebase_list_documents or knowledgebase_search. With only an id, the result is an overview with the page count and any PDF pages without readable text. Set page to read a whole page, or range to read selected lines of one page; the result gives the page's line count. Pages, lines and columns are numbered from 1.\n\n" +
		"A selection longer than 16,384 characters is refused; read a long page in line ranges instead. Use knowledgebase_read_table to read a fixed-layout table as cells."

	readTableDescription = "Read a fixed-layout table in a document as rows of cells.\n\n" +
		"First read the page with knowledgebase_read_document to find the header line and the lines that hold the rows, then pass the same document id and revision. Each cell gives its column positions on its source line. Rows whose columns do not line up with the header, and ranges without text, are listed as gaps with their locations.\n\n" +
		"A table can span up to 256 lines and 16 columns. Check values read from scanned pages against the original page before citing them."

	readResearchDescription = "Read a reviewed research work with its method, accepted claims and evidence.\n\n" +
		"Use it when the user points to reviewed research in the current Project, to reuse its method or check its conclusions. The result gives the research method, each accepted claim with its reason and cited passages, and a state of current or recheck. Recheck means a cited source or the reviewed report has changed since review; verify claims and passages marked for recheck again before relying on them. When a cited source is no longer available, the title and method are left out."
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
	server := sdk.NewServer(&sdk.Implementation{Name: "flame.knowledgebase", Version: "1.0.0"}, &sdk.ServerOptions{Instructions: serverInstructions})
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		return nil, err
	}
	tools, err := knowledgeTools(library)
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
			return library.store.summaries(ctx, command.Input.Project)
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
func knowledgeTools(library *library) ([]tool.Tool, error) {
	search, err := tool.NewFunc(tool.FuncConfig{Name: searchTool, Description: searchDescription, Effect: tool.EffectSafe}, func(ctx context.Context, input wire.ToolSearchInput) ([]knowledge.Match, error) {
		project, err := runProject(ctx)
		if err != nil {
			return nil, err
		}
		return modelResult(library.search(ctx, wire.SearchInput{Query: input.Query, Limit: input.Limit, Project: project}))
	})
	if err != nil {
		return nil, err
	}
	list, err := tool.NewFunc(tool.FuncConfig{Name: listDocumentsTool, Description: listDocumentsDescription, Effect: tool.EffectSafe}, func(ctx context.Context, _ struct{}) ([]knowledge.Summary, error) {
		project, err := runProject(ctx)
		if err != nil {
			return nil, err
		}
		return library.store.summaries(ctx, project)
	})
	if err != nil {
		return nil, err
	}
	read, err := tool.NewFunc(tool.FuncConfig{Name: readDocumentTool, Description: readDocumentDescription, Effect: tool.EffectSafe}, func(ctx context.Context, input wire.ToolReadInput) (wire.DocumentRead, error) {
		project, err := runProject(ctx)
		if err != nil {
			return wire.DocumentRead{}, err
		}
		return modelResult(library.readForModel(ctx, project, input))
	})
	if err != nil {
		return nil, err
	}
	table, err := tool.NewFunc(tool.FuncConfig{Name: readTableTool, Description: readTableDescription, Effect: tool.EffectSafe}, func(ctx context.Context, input wire.ToolTableInput) (wire.TableRead, error) {
		project, err := runProject(ctx)
		if err != nil {
			return wire.TableRead{}, err
		}
		return modelResult(library.readTable(ctx, wire.TableInput{Project: project, ID: input.ID, Revision: input.Revision, TableSelection: knowledge.TableSelection{Header: input.Header, Ranges: input.Ranges}}))
	})
	if err != nil {
		return nil, err
	}
	work, err := tool.NewFunc(tool.FuncConfig{Name: readResearchTool, Description: readResearchDescription, Effect: tool.EffectSafe}, func(ctx context.Context, input wire.ToolWorkInput) (wire.WorkView, error) {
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

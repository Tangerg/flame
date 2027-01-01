package main

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	rpc "github.com/Tangerg/flame/plugins/knowledgebase/internal/contract"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backendtest"
	"github.com/Tangerg/flame/sdk/go/plugin/process"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// openKnowledge prepares the production unit in this process; embed answers
// the backend's host embedding calls.
func openKnowledge(t *testing.T, data string, embed embed) map[string]frame.Service {
	t.Helper()
	unit, err := newUnit(data)
	if err != nil {
		t.Fatal(err)
	}
	method, err := pluginsdk.TextEmbeddingMethod()
	if err != nil {
		t.Fatal(err)
	}
	contract, err := frame.NewCapability(process.HostReference, method.Method())
	if err != nil {
		t.Fatal(err)
	}
	embedding, err := pluginsdk.TextEmbeddingImplementation(embed)
	if err != nil {
		t.Fatal(err)
	}
	host, err := frame.Implement(contract, embedding)
	if err != nil {
		t.Fatal(err)
	}
	setup, _ := backendtest.NewSetup(t)
	setup.Host = host
	prepared, err := unit.Open(t.Context(), setup)
	if err != nil {
		t.Fatal(err)
	}
	return prepared.Exports
}

func callKnowledgeTool(t *testing.T, tools frame.Service, id, name string, input any) pluginsdk.ToolResult {
	t.Helper()
	ctx, err := framecall.WithInvocation(t.Context(), framecall.Invocation{ID: id, Origin: extension.Model, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "knowledge"}})
	if err != nil {
		t.Fatal(err)
	}
	arguments, err := framevalue.EncodeJSON(input)
	if err != nil {
		t.Fatal(err)
	}
	command, err := pluginsdk.ToolCallCommandID(id)
	if err != nil {
		t.Fatal(err)
	}
	methods, err := pluginsdk.NewToolMethods()
	if err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	result, err := methods.Call.Command(ctx, tools, command, pluginsdk.ToolCall{Name: name, Arguments: arguments.Bytes(), Execution: pluginsdk.Execution{SessionID: "ses_tools", CWD: workspace, Workspace: workspace}})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestTypedToolAndContextEntriesRetrieveThroughTheSameHostEmbedding(t *testing.T) {
	data := t.TempDir()
	var space atomic.Value
	space.Store("space-a")
	var calls atomic.Int32
	exports := openKnowledge(t, data, func(ctx context.Context, texts []string) (pluginsdk.TextEmbeddings, error) {
		if caller, found := framecall.InvocationFrom(ctx); !found || caller.Parent == "" {
			t.Errorf("embedding lost calling owner: %+v", caller)
		}
		calls.Add(1)
		vectors := make([][]float32, len(texts))
		for i, text := range texts {
			vectors[i] = []float32{float32(strings.Count(text, "apple")), 1}
		}
		return pluginsdk.TextEmbeddings{Space: space.Load().(string), Vectors: vectors}, nil
	})
	knowledgebase, tools := exports[contribution], exports[process.ToolsExport]
	owner, err := framecall.WithInvocation(t.Context(), framecall.Invocation{ID: "knowledge-entry", Origin: extension.Human, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "knowledge"}})
	if err != nil {
		t.Fatal(err)
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	input := wire.ImportInput{Content: knowledge.Content{
		Metadata: knowledge.Metadata{ID: "fruit", Title: "Fruit guide", Source: "docs/fruit.md"},
		Text:     "apple apple apple",
	}}
	if _, err := contracts.Import.Command(owner, knowledgebase, "import-original", input); err != nil {
		t.Fatal(err)
	}
	query := wire.SearchInput{Query: "apple", Limit: 2}
	toolQuery := wire.ToolSearchInput{Query: query.Query, Limit: query.Limit}
	typed, err := contracts.Search.Query(owner, knowledgebase, query)
	if err != nil {
		t.Fatal(err)
	}
	result := callKnowledgeTool(t, tools, "model-search", searchTool, toolQuery)
	if result.FailureKind != "" {
		t.Fatalf("model retrieval = %+v", result)
	}
	var fromTool []knowledge.Match
	if err := json.Unmarshal(result.Output.Details, &fromTool); err != nil || !reflect.DeepEqual(fromTool, typed) {
		t.Fatalf("typed and Tool retrieval diverged: %+v, %+v, %v", typed, fromTool, err)
	}
	beforeRead := calls.Load()
	location := wire.ToolReadInput{ID: input.Content.ID, Page: 1}
	read, err := contracts.Read.Query(t.Context(), knowledgebase, wire.ReadInput{ReadSelection: wire.ReadSelection(location)})
	if err != nil || read.Text != input.Content.Text || read.Document.Revision != 1 {
		t.Fatalf("typed original read: %+v %v", read, err)
	}
	readResult := callKnowledgeTool(t, tools, "model-read", readDocumentTool, location)
	if readResult.FailureKind != "" {
		t.Fatalf("model original read without an embedding call: %+v", readResult)
	}
	var modelRead struct {
		Document  knowledge.Header `json:"document"`
		Text      string           `json:"text"`
		Page      int              `json:"page"`
		Pages     int              `json:"pages"`
		PageLines int              `json:"page_lines"`
	}
	if err := json.Unmarshal(readResult.Output.Details, &modelRead, json.RejectUnknownMembers(true)); err != nil || wire.DocumentRead(modelRead) != read || calls.Load() != beforeRead {
		t.Fatalf("model and typed reads diverged or performed embedding: %+v calls=%d %v", modelRead, calls.Load(), err)
	}
	contextMethod, err := pluginsdk.RunContextMethod()
	if err != nil {
		t.Fatal(err)
	}
	contribute := func(message string) pluginsdk.RunContext {
		t.Helper()
		contributed, err := contextMethod.Query(owner, exports[contextContribution], pluginsdk.RunContextRequest{Execution: pluginsdk.Execution{SessionID: "ses_context", CWD: data, Workspace: data}, Message: message})
		if err != nil {
			t.Fatal(err)
		}
		return contributed
	}
	if contributed := contribute("apple"); contributed.Standing != "" || !strings.Contains(contributed.Relevant, "docs/fruit.md") {
		t.Fatalf("context lost its citation: %+v", contributed)
	}
	if contributed := contribute(" \n"); contributed != (pluginsdk.RunContext{}) || calls.Load() != 4 {
		t.Fatalf("context without a message = %+v, embedding calls=%d", contributed, calls.Load())
	}
	t.Run("source_access_and_repair_with_a_damaged_Project_index", func(t *testing.T) {
		ctx := t.Context()
		private := wire.ImportInput{Content: knowledge.Content{
			Metadata: knowledge.Metadata{ID: "private", Project: "beta", Title: "Private", Source: "private.md"},
			Text:     "apple",
		}}
		if _, err := contracts.Import.Command(owner, knowledgebase, "import-private", private); err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open("sqlite", filepath.Join(data, databaseFile))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.ExecContext(ctx, `UPDATE documents SET vectors=zeroblob(4) WHERE id='private'`); err != nil {
			t.Fatal(err)
		}
		if _, err := contracts.Search.Query(owner, knowledgebase, query); err != nil {
			t.Fatalf("another Project blocked shared search: %v", err)
		}
		if summaries, err := contracts.List.Query(ctx, knowledgebase, wire.ListInput{Project: "beta"}); err != nil || len(summaries) != 2 || summaries[1].ID != "private" {
			t.Fatalf("source catalog: %+v, %v", summaries, err)
		}
		at := wire.ReadInput{Project: "beta", ReadSelection: wire.ReadSelection{ID: "private", Page: 1}}
		if document, err := contracts.Read.Query(ctx, knowledgebase, at); err != nil || document.Text != private.Content.Text {
			t.Fatalf("source read: %+v, %v", document, err)
		}
		projectQuery := wire.SearchInput{Project: "beta", Query: "apple", Limit: 2}
		if _, err := contracts.Search.Query(owner, knowledgebase, projectQuery); err == nil {
			t.Fatal("damaged visible index returned search results")
		}
		if _, err := db.ExecContext(ctx, `UPDATE documents SET vectors=zeroblob(8) WHERE id='private'`); err != nil {
			t.Fatal(err)
		}
		if _, err := contracts.Search.Query(owner, knowledgebase, projectQuery); !refusedAs(err, "invalid_index") {
			t.Fatalf("a zero vector with the expected dimension must require reindexing: %v", err)
		}
		if _, err := contracts.Reindex.Command(owner, knowledgebase, "repair-private", wire.DocumentInput{ID: "private", ExpectedRevision: 1}); err != nil {
			t.Fatal(err)
		}
		hits, err := contracts.Search.Query(owner, knowledgebase, projectQuery)
		if err != nil || len(hits) != 2 {
			t.Fatalf("rebuilt search: %v, %v", hits, err)
		}
		for _, hit := range hits {
			if hit.Document.ID == "private" && hit.Document.Revision == 2 {
				return
			}
		}
		t.Fatal("rebuilt revision missing from search")
	})
	space.Store("space-b")
	if _, err := contracts.Search.Query(owner, knowledgebase, query); err == nil {
		t.Fatal("changed space became a successful retrieval")
	} else if refusal, ok := frame.RefusalOf(err); !ok || refusal.Code != "embedding_space_changed" {
		t.Fatalf("changed space refusal = %v", err)
	}
	if contributed := contribute("apple"); contributed != (pluginsdk.RunContext{}) {
		t.Fatalf("a failed lookup contributed %+v", contributed)
	}
	if result := callKnowledgeTool(t, tools, "model-search-changed", searchTool, toolQuery); result.FailureKind == "" {
		t.Fatalf("Tool space mismatch lost its known refusal: %+v", result)
	}
	if _, err := contracts.Delete.Command(owner, knowledgebase, "delete-original", wire.DocumentInput{ID: "fruit", ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := contracts.Import.Command(owner, knowledgebase, "reimport", input); err == nil {
		t.Fatal("deleted identity admitted an old revision again")
	}
}

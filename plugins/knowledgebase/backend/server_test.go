package main

import (
	"context"
	"database/sql"
	json "encoding/json/v2"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	frame "github.com/Tangerg/frame/sdk/go"

	rpc "github.com/Tangerg/flame/plugins/knowledgebase/internal/contract"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"

	framecall "github.com/Tangerg/frame/sdk/go/call"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/chat"
)

func TestMain(tests *testing.M) {
	if os.Getenv("FLAME_TEST_KNOWLEDGE_PROCESS") == "1" {
		main()
		return
	}
	os.Exit(tests.Run())
}

func TestTypedToolAndContextEntriesRetrieveThroughTheSameHostEmbedding(t *testing.T) {
	data := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(executable)
	command.Env = append(os.Environ(), "FLAME_TEST_KNOWLEDGE_PROCESS=1", "PLUGIN_DATA="+data)
	client := sdk.NewClient(&sdk.Implementation{Name: "knowledge-test"}, nil)
	if err := pluginmcp.RegisterClient(client); err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(t.Context(), &sdk.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	if err := pluginmcp.SetUp(t.Context(), session, []pluginmcp.SetupContribution{}, sdk.ParamsBase{}); err != nil {
		t.Fatal(err)
	}
	if err := pluginmcp.Activate(t.Context(), session); err != nil {
		t.Fatal(err)
	}
	host := pluginmcp.NewCallbacks()
	t.Cleanup(func() { _ = host.Close() })
	if err := host.AdmitSession(session); err != nil {
		t.Fatal(err)
	}
	var space atomic.Value
	space.Store("space-a")
	var calls atomic.Int32
	embedding, err := pluginsdk.NewTextEmbeddingCallback(func(ctx context.Context, command pluginmcp.Command[[]string]) (pluginsdk.TextEmbeddings, error) {
		owner, err := pluginmcp.InvocationFromContext(ctx)
		if err != nil || owner.ID != string(command.ID) || owner.Parent != "knowledge-entry" {
			t.Errorf("embedding lost calling owner: %+v, %v", owner, err)
		}
		calls.Add(1)
		vectors := make([][]float32, len(command.Input))
		for i, text := range command.Input {
			vectors[i] = []float32{float32(strings.Count(text, "apple")), 1}
		}
		return pluginsdk.TextEmbeddings{Space: space.Load().(string), Vectors: vectors}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := pluginmcp.WithInvocation(t.Context(), framecall.Invocation{ID: "knowledge-entry", Origin: extension.Human, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "knowledge"}})
	if err != nil {
		t.Fatal(err)
	}
	ref, release, err := host.Open(owner, session, pluginmcp.CallbackLimits{MaxRequestBytes: 1 << 20, MaxResponseBytes: 1 << 20}, embedding)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	metadata, err := pluginmcp.CallbackMetadata(ref)
	if err != nil {
		t.Fatal(err)
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	exported, err := pluginmcp.ResolveCapability(t.Context(), session, "knowledgebase", contracts.Capability)
	if err != nil {
		t.Fatal(err)
	}
	importMethod, err := exported.Method(contracts.Import.Name())
	if err != nil {
		t.Fatal(err)
	}
	input := wire.ImportInput{Content: knowledge.Content{ID: "fruit", Title: "Fruit guide", Source: "docs/fruit.md", Text: "apple apple apple"}}
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := importMethod.InvokeWithMetadata(owner, "import-original", admitted, metadata); err != nil {
		t.Fatal(err)
	}
	searchMethod, err := exported.Method(contracts.Search.Name())
	if err != nil {
		t.Fatal(err)
	}
	query := wire.SearchInput{Query: "apple", Limit: 2}
	toolQuery := wire.ToolSearchInput{Query: query.Query, Limit: query.Limit}
	queryJSON, err := framevalue.EncodeJSON(query)
	if err != nil {
		t.Fatal(err)
	}
	typed, err := searchMethod.InvokeWithMetadata(owner, "", queryJSON, metadata)
	if err != nil {
		t.Fatal(err)
	}
	toolMeta := maps.Clone(metadata.Meta)
	if err := toolMeta.Set(pluginmcp.InvocationMetadataKey, framecall.Invocation{ID: "model-search", Origin: extension.Model, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "knowledge"}}); err != nil {
		t.Fatal(err)
	}
	if err := toolMeta.Set(pluginmcp.ToolContextMetadataKey, pluginsdk.ToolContext{CWD: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: searchTool, Arguments: toolQuery, Meta: toolMeta})
	if err != nil || result.IsError {
		t.Fatalf("model retrieval = %+v, %v", result, err)
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	toolJSON, err := framevalue.ParseJSON(encoded)
	if err != nil || toolJSON != typed {
		t.Fatalf("typed and Tool retrieval diverged: %s, %s, %v", typed.String(), toolJSON.String(), err)
	}
	readMethod, err := contracts.Read.Bind(exported)
	if err != nil {
		t.Fatal(err)
	}
	beforeRead := calls.Load()
	location := wire.ToolReadInput{ID: input.Content.ID, Page: 1}
	read, err := readMethod.Call(t.Context(), wire.ReadInput{ReadSelection: wire.ReadSelection(location)})
	if err != nil || read.Text != input.Content.Text || read.Document.Revision != 1 {
		t.Fatalf("typed original read: %+v %v", read, err)
	}
	var readMeta sdk.Meta
	if err := readMeta.Set(pluginmcp.InvocationMetadataKey, framecall.Invocation{ID: "model-read", Origin: extension.Model, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "knowledge"}}); err != nil {
		t.Fatal(err)
	}
	if err := readMeta.Set(pluginmcp.ToolContextMetadataKey, pluginsdk.ToolContext{CWD: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	readResult, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: readDocumentTool, Arguments: location, Meta: readMeta})
	if err != nil || readResult.IsError {
		t.Fatalf("model original read without an embedding callback: %+v %v", readResult, err)
	}
	encodedRead, err := json.Marshal(readResult.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var modelRead struct {
		Document  knowledge.Header `json:"document"`
		Text      string           `json:"text"`
		Page      int              `json:"page"`
		Pages     int              `json:"pages"`
		PageLines int              `json:"page_lines"`
	}
	if err := json.Unmarshal(encodedRead, &modelRead, json.RejectUnknownMembers(true)); err != nil || wire.DocumentRead(modelRead) != read || calls.Load() != beforeRead {
		t.Fatalf("model and typed reads diverged or performed embedding: %+v calls=%d %v", modelRead, calls.Load(), err)
	}
	contextContract, err := pluginsdk.ModelContextContract()
	if err != nil {
		t.Fatal(err)
	}
	contextExport, err := pluginmcp.ResolveCapability(t.Context(), session, "context", contextContract)
	if err != nil {
		t.Fatal(err)
	}
	contextMethod, err := pluginsdk.ModelContextMethod()
	if err != nil {
		t.Fatal(err)
	}
	contextBinding, err := contextExport.Method(contextMethod.Name())
	if err != nil {
		t.Fatal(err)
	}
	request := pluginsdk.ModelContextRequest{Use: flamemodel.Interaction, Provider: "test", Model: "test", Request: chat.Request{Messages: []chat.Message{chat.NewUserMessage(chat.NewTextPart("apple"))}}}
	request.UserMessage = new(request.Request.Messages[0].Clone())
	request.Request.Messages = append(request.Request.Messages, chat.NewUserMessage(chat.NewTextPart("host-owned catalog tail")))
	contextInput, err := framevalue.EncodeJSON(request)
	if err != nil {
		t.Fatal(err)
	}
	contextOwner, err := pluginmcp.WithInvocation(t.Context(), framecall.Invocation{ID: "context-entry", Origin: extension.Model, Target: framecall.Target{Scope: "call", Reference: "context-entry"}})
	if err != nil {
		t.Fatal(err)
	}
	contribution, err := contextBinding.InvokeWithMetadata(contextOwner, "", contextInput, metadata)
	if err != nil {
		t.Fatal(err)
	}
	var contextResult pluginsdk.ModelContextResult
	if err := json.Unmarshal(contribution.Bytes(), &contextResult); err != nil {
		t.Fatal(err)
	}
	if err := contextResult.Validate(); err != nil || len(contextResult.Content) != 1 || !strings.Contains(contextResult.Content[0].Text, "docs/fruit.md") {
		t.Fatalf("context lost citation or changed conversation roles: %+v, %v", contextResult, err)
	}
	if calls.Load() != 4 {
		t.Fatalf("unexpected embedding attempts: %d", calls.Load())
	}
	for _, use := range []flamemodel.Use{flamemodel.Utility, flamemodel.Independent} {
		request.Use = use
		input, err := framevalue.EncodeJSON(request)
		if err != nil {
			t.Fatal(err)
		}
		contribution, err := contextBinding.InvokeWithMetadata(contextOwner, "", input, metadata)
		if err != nil {
			t.Fatal(err)
		}
		var result pluginsdk.ModelContextResult
		if err := json.Unmarshal(contribution.Bytes(), &result); err != nil || len(result.Content) != 0 || calls.Load() != 4 {
			t.Fatalf("%s context performed user retrieval: %+v calls=%d error=%v", use, result, calls.Load(), err)
		}
	}
	t.Run("source access and repair with a damaged Project index", func(t *testing.T) {
		ctx := t.Context()
		private := wire.ImportInput{Content: knowledge.Content{ID: "private", Project: "beta", Title: "Private", Source: "private.md", Text: "apple"}}
		encoded, err := framevalue.EncodeJSON(private)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := importMethod.InvokeWithMetadata(owner, "import-private", encoded, metadata); err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open("sqlite", filepath.Join(data, "knowledgebase.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.ExecContext(ctx, `UPDATE documents SET vectors='[]' WHERE id='private'`); err != nil {
			t.Fatal(err)
		}
		if _, err := searchMethod.InvokeWithMetadata(owner, "", queryJSON, metadata); err != nil {
			t.Fatalf("another Project blocked shared search: %v", err)
		}
		listMethod, err := contracts.List.Bind(exported)
		if err != nil {
			t.Fatal(err)
		}
		if summaries, err := listMethod.Call(ctx, wire.ListInput{Project: "beta"}); err != nil || len(summaries) != 2 || summaries[1].ID != "private" {
			t.Fatalf("source catalog: %+v, %v", summaries, err)
		}
		at := wire.ReadInput{Project: "beta", ReadSelection: wire.ReadSelection{ID: "private", Page: 1}}
		if document, err := readMethod.Call(ctx, at); err != nil || document.Text != private.Content.Text {
			t.Fatalf("source read: %+v, %v", document, err)
		}
		projectQuery, err := framevalue.EncodeJSON(wire.SearchInput{Project: "beta", Query: "apple", Limit: 2})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := searchMethod.InvokeWithMetadata(owner, "", projectQuery, metadata); err == nil {
			t.Fatal("damaged visible index returned search results")
		}
		reindex, err := exported.Method(contracts.Reindex.Name())
		if err != nil {
			t.Fatal(err)
		}
		repair, err := framevalue.EncodeJSON(wire.DocumentInput{ID: "private", ExpectedRevision: 1})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := reindex.InvokeWithMetadata(owner, "repair-private", repair, metadata); err != nil {
			t.Fatal(err)
		}
		result, err := searchMethod.InvokeWithMetadata(owner, "", projectQuery, metadata)
		var hits []knowledge.Match
		if err != nil || result.Decode(&hits) != nil || len(hits) != 2 {
			t.Fatalf("rebuilt search: %v, %v", result, err)
		}
		for _, hit := range hits {
			if hit.Document.ID == "private" && hit.Document.Revision == 2 {
				return
			}
		}
		t.Fatal("rebuilt revision missing from search")
	})
	space.Store("space-b")
	if _, err := searchMethod.InvokeWithMetadata(owner, "", queryJSON, metadata); err == nil {
		t.Fatal("changed space became a successful retrieval")
	} else if refusal, ok := errors.AsType[*frame.Refusal](err); !ok || refusal.Code != "embedding_space_changed" {
		t.Fatalf("changed space refusal = %v", err)
	}
	result, err = session.CallTool(t.Context(), &sdk.CallToolParams{Name: searchTool, Arguments: toolQuery, Meta: toolMeta})
	if err != nil || !result.IsError {
		t.Fatalf("Tool space mismatch lost its known refusal: %+v, %v", result, err)
	}
	deleteMethod, err := exported.Method(contracts.Delete.Name())
	if err != nil {
		t.Fatal(err)
	}
	deleteInput, err := framevalue.EncodeJSON(wire.DocumentInput{ID: "fruit", ExpectedRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deleteMethod.Invoke(owner, "delete-original", deleteInput); err != nil {
		t.Fatal(err)
	}
	if _, err := importMethod.InvokeWithMetadata(owner, "reimport", admitted, metadata); err == nil {
		t.Fatal("deleted identity admitted an old revision again")
	}
}

package bootstrap

import (
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	framecall "github.com/Tangerg/frame/call"
	framevalue "github.com/Tangerg/frame/value"
)

func TestKnowledgeBaseIndexesLongMaterialAtOneRevision(t *testing.T) {
	const clause = "最终验收期限为九十天。"
	const refusedClause = "供应商撤回了最后一页。"
	kb := &knowledgeProvider{
		t: t, toolArguments: `{"id":"long-material","revision":1,"range":{"page":2,"firstLine":123,"lastLine":123}}`,
		referenced: map[string]string{}, retrieved: map[string]string{},
	}
	var mu sync.Mutex
	var batches [][]string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if !strings.HasSuffix(request.URL.Path, "/embeddings") {
			kb.ServeHTTP(w, request)
			return
		}
		var input struct {
			Input []string `json:"input"`
		}
		if err := json.UnmarshalRead(request.Body, &input); err != nil {
			t.Error(err)
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		mu.Lock()
		batches = append(batches, input.Input)
		mu.Unlock()
		data := make([]map[string]any, len(input.Input))
		for index, text := range input.Input {
			if strings.Contains(text, refusedClause) {
				http.Error(w, "embedding provider refused this batch", http.StatusBadRequest)
				return
			}
			vector := []float64{1, 0}
			if strings.Contains(text, clause) {
				vector = []float64{0, 1}
			}
			data[index] = map[string]any{"object": "embedding", "index": index, "embedding": vector}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.MarshalWrite(w, map[string]any{"object": "list", "model": "text-embedding-3-small", "data": data}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(provider.Close)
	takeBatches := func() [][]string {
		mu.Lock()
		defer mu.Unlock()
		result := batches
		batches = nil
		return result
	}
	requireWholeIndex := func(source string) {
		t.Helper()
		writes := takeBatches()
		if len(writes) < 2 || strings.Join(slices.Concat(writes...), "") != source {
			t.Fatalf("expected multiple embedding batches covering the complete source, got %d batches", len(writes))
		}
	}
	cfg := poMCPConfig(t)
	cfg.modelProviders = nil
	cfg.approvalMode = approval.ModeYolo
	cfg.defaultSelection = testsupport.MustModelSelection("openai-compatible", "knowledge-model")
	r := poMCPOpen(t, cfg)
	activateModelProviders(r)
	if _, err := r.host.application.delivery.Models.ListProviders(t.Context()); err != nil {
		t.Fatal(err)
	}
	base, token := provider.URL+"/v1", "local-long-material"
	for _, name := range []string{"openai", "openai-compatible"} {
		r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Provider: name,
			BaseURL: &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &base},
			APIKey:  &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: &token},
		}, "long-material-provider-"+name)
	}
	r.must(delivery.ModelsSetEmbeddingRole, protocol.EmbeddingRole{Provider: "openai", Model: "text-embedding-3-small"}, "long-material-embedding")
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "knowledgebase"))
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "knowledgebase"}
	for _, tool := range r.poMCPTools(server, func(tools []protocol.MCPTool) bool {
		return slices.ContainsFunc(tools, func(tool protocol.MCPTool) bool { return tool.Name == "read_knowledge_document" })
	}) {
		if tool.Name == "read_knowledge_document" {
			kb.toolName.Store(tool.ModelName)
		}
	}
	contract, err := plugincontract.ParseCapability([]byte(testsupport.KnowledgebaseCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	invoke := func(method string, input any, key string) protocol.OperationResult {
		t.Helper()
		admitted, err := framevalue.EncodeJSON(input)
		if err != nil {
			t.Fatal(err)
		}
		return r.endpoint.Invoke(t.Context(), delivery.PluginsCall, protocol.CallPluginRequest{
			Route: protocol.PluginCallRoute{
				InstallationID: installed.ID, Digest: installed.Selected.Digest, Contribution: "knowledgebase-operations",
				Contract: contract.Identity().String(), Method: method,
				Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
			},
			Input: admitted.String(),
		}, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}, IdempotencyKey: key})
	}
	call := func(method string, input any, key string) string {
		t.Helper()
		reply, err := invoke(method, input, key).Response[*protocol.CallPluginResponse](method)
		if err != nil {
			t.Fatal(err)
		}
		if reply.Failure != nil {
			t.Fatal(reply.Failure)
		}
		return reply.Output
	}
	read := func(selection map[string]any) testsupport.KnowledgebaseDocumentRead {
		t.Helper()
		selection["id"] = "long-material"
		var opened testsupport.KnowledgebaseDocumentRead
		if err := json.Unmarshal([]byte(call(testsupport.KnowledgebaseReadV2Method, selection, "")), &opened); err != nil {
			t.Fatal(err)
		}
		return opened
	}
	firstPage := strings.Repeat("材料交付、验收、付款及复核条件以双方确认的版本为准。\n", 1800)
	lastPage := strings.Repeat("复核记录由项目负责人签字确认。\n", 120) + "\n# 最后一页\n" + clause
	source := firstPage + "\f" + lastPage
	input := testsupport.KnowledgebaseImportInput{
		Content: &testsupport.KnowledgebaseContent{
			Id: "long-material", Title: "Project terms", Source: "project-terms.md", Text: source,
		},
		ExpectedRevision: generatedNumber(t, "0"),
	}
	imported := call(testsupport.KnowledgebaseImportV1Method, input, "import-long-material")
	requireWholeIndex(source)
	if replay := call(testsupport.KnowledgebaseImportV1Method, input, "import-long-material"); replay != imported || len(takeBatches()) != 0 {
		t.Fatal("replaying the import changed its result or called the embedding provider")
	}
	overview := read(map[string]any{})
	if overview.Text != "" || overview.Pages.String() != "2" || overview.Document.Revision.String() != "1" {
		t.Fatalf("wrong overview for a two-page source: %+v", overview)
	}
	head := read(map[string]any{"page": 1})
	tail := read(map[string]any{"page": 2})
	if head.Text != firstPage || tail.Text != lastPage {
		t.Fatal("reading both pages did not return the complete stored text")
	}
	coordinate := map[string]int{"page": 2, "firstLine": 123, "lastLine": 123}
	if selected := read(map[string]any{"range": coordinate}); selected.Text != clause || selected.PageLines.String() != "123" {
		t.Fatalf("wrong exact source range: %+v", selected)
	}
	var matches []struct {
		Document struct {
			ID       string `json:"id"`
			Revision int    `json:"revision"`
		} `json:"document"`
		Start struct {
			Page   int `json:"page"`
			Line   int `json:"line"`
			Column int `json:"column"`
		} `json:"start"`
		Text string `json:"text"`
	}
	search := call(testsupport.KnowledgebaseSearchV2Method, map[string]any{"query": clause, "limit": 1}, "")
	if err := json.Unmarshal([]byte(search), &matches); err != nil || len(matches) != 1 {
		t.Fatalf("could not find the final clause: %s (%v)", search, err)
	}
	match := matches[0]
	if match.Document.ID != "long-material" || match.Document.Revision != 1 || match.Start.Page != 2 || !strings.Contains(match.Text, clause) {
		t.Fatalf("search did not identify the clause at the retained source: %+v", match)
	}
	lines := strings.Split(lastPage, "\n")
	if match.Start.Line < 1 || match.Start.Line > len(lines) {
		t.Fatalf("search returned a line outside its page: %+v", match.Start)
	}
	suffix := []rune(strings.Join(lines[match.Start.Line-1:], "\n"))
	if match.Start.Column < 1 || match.Start.Column > len(suffix) || !strings.HasPrefix(string(suffix[match.Start.Column-1:]), match.Text) {
		t.Fatalf("search location does not match the original: %+v", match.Start)
	}
	takeBatches()
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Verify the final clause"}, "session-long-material").(*protocol.Session)
	run := r.endpoint.Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Inspect the final clause in the original."}},
	}, protocol.CallMetadata{IdempotencyKey: "run-long-material", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if run.Failure != nil {
		t.Fatal(run.Failure)
	}
	for _, err := range run.Events {
		if err != nil {
			t.Fatal(err)
		}
	}
	started := run.Value.(*protocol.StartRunResponse)
	finished := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: started.RunID}, "").(*protocol.RunRef)
	if finished.Outcome == nil || finished.Outcome.Type != protocol.OutcomeCompleted {
		t.Fatalf("the source inspection Run did not complete: %+v", finished.Outcome)
	}
	var modelRead testsupport.KnowledgebaseDocumentRead
	output, _ := kb.toolOutput.Load().(string)
	if err := json.Unmarshal([]byte(output), &modelRead); err != nil || modelRead.Text != clause || len(takeBatches()) != 0 {
		t.Fatalf("model did not read the exact original range without embeddings: %s (%v)", output, err)
	}
	input.ExpectedRevision = overview.Document.Revision
	input.Content.Text = firstPage + "\f" + strings.Replace(lastPage, clause, refusedClause, 1)
	rejected := invoke(testsupport.KnowledgebaseImportV1Method, input, "replace-with-refused-batch")
	if reply, ok := rejected.Value.(*protocol.CallPluginResponse); rejected.Failure == nil && (!ok || reply.Failure == nil) {
		t.Fatal("replacement succeeded despite the provider refusing its final batch")
	}
	requireWholeIndex(input.Content.Text)
	if current := read(map[string]any{"page": 2}); current.Document.Revision.String() != "1" || current.Text != lastPage {
		t.Fatal("a failed late batch replaced the document or advanced its revision")
	}
	call(testsupport.KnowledgebaseReindexV1Method, map[string]any{"id": input.Content.Id, "expectedRevision": 1}, "reindex-long-material")
	requireWholeIndex(source)
	historical := read(map[string]any{"revision": 1, "range": coordinate})
	if historical.Document.Revision.String() != "1" || historical.Text != clause || read(map[string]any{}).Document.Revision.String() != "2" {
		t.Fatal("reindex did not keep the exact original range accessible by its old revision")
	}
}

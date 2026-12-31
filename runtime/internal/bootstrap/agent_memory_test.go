package bootstrap

import (
	json "encoding/json/v2"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMemoryEditSurvivesBackendAndRuntimeRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	r.awaitTool(installed.ID, "memory_search")
	fact := testsupport.MemoryAddV3Input{Scope: testsupport.MemoryAddV3InputScopeProject, Cwd: cfg.defaultWorkspacePath, Content: "original fact"}
	item := mustMemoryAdd(r, memoryAddRequest(r, installed.ID, fact), fixtureCommandKey("add-memory"))
	content := "user correction"
	pinned := true
	request := memoryRequest(r, installed.ID, testsupport.MemoryUpdateV3Method, testsupport.MemoryUpdateV3Input{
		Id: testsupport.MemoryUpdateV3InputItemID(item.Id), ExpectedRevision: item.Revision, Content: &content, Pinned: &pinned,
	})
	edited := pluginOutput[testsupport.MemoryUpdateV3Output](r, request, fixtureCommandKey("edit-memory"))
	if string(edited.Id) != string(item.Id) || edited.Content != content || !edited.Pinned || edited.Origin != testsupport.MemoryUpdateV3OutputOriginUser || edited.Status != testsupport.MemoryUpdateV3OutputStatusActive || string(edited.CreatedAt) != string(item.CreatedAt) {
		t.Fatalf("edited memory=%+v", edited)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	r.awaitTool(installed.ID, "memory_search")
	page := readMemoryPage(r, installed.ID, testsupport.MemoryListV3Input{Scope: testsupport.MemoryListV3InputScopeProject, Cwd: cfg.defaultWorkspacePath})

	if len(page.Rows) != 1 || generatedJSON(t, page.Rows[0]) != generatedJSON(t, edited) {
		t.Fatalf("restart lost user correction=%+v", page.Rows)
	}
	replay := mustMemoryAdd(r, memoryAddRequest(r, installed.ID, fact), fixtureCommandKey("add-memory"))
	if replay.Id != item.Id {
		t.Fatalf("command replay created another memory=%+v", replay)
	}
}

func TestMemoryPageContinuesPastAnUnpinnedFact(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	r.awaitTool(installed.ID, "memory_search")
	add := func(text string) *testsupport.MemoryAddV3OutputItem {
		input := testsupport.MemoryAddV3Input{Scope: testsupport.MemoryAddV3InputScopeUser, Content: text}
		return mustMemoryAdd(r, memoryAddRequest(r, installed.ID, input), fixtureCommandKey(text))
	}
	selected := add("selected")
	update := testsupport.MemoryUpdateV3Input{Id: testsupport.MemoryUpdateV3InputItemID(selected.Id), ExpectedRevision: selected.Revision, Pinned: new(true)}
	pin := memoryRequest(r, installed.ID, testsupport.MemoryUpdateV3Method, update)
	pinned := pluginOutput[testsupport.MemoryUpdateV3Output](r, pin, fixtureCommandKey("pin"))
	remaining := add("remaining")
	query := testsupport.MemoryListV3Input{Scope: testsupport.MemoryListV3InputScopeUser, Limit: generatedNumber(t, "1")}
	first := readMemoryPage(r, installed.ID, query)
	if len(first.Rows) != 1 || string(first.Rows[0].Id) != string(update.Id) || !first.Rows[0].Pinned || first.NextCursor == "" {
		t.Fatalf("first page = %+v, want pinned fact and continuation", first)
	}

	update.Pinned, update.ExpectedRevision = new(false), pinned.Revision
	unpin := memoryRequest(r, installed.ID, testsupport.MemoryUpdateV3Method, update)
	pluginOutput[testsupport.MemoryUpdateV3Output](r, unpin, fixtureCommandKey("unpin"))
	later := add("later")
	query.Cursor = first.NextCursor
	last := readMemoryPage(r, installed.ID, query)
	if len(last.Rows) != 1 || string(last.Rows[0].Id) != string(remaining.Id) || last.NextCursor != "" {
		t.Fatalf("continuation = %s, want only the remaining fact", generatedJSON(t, last))
	}
	fresh := readMemoryPage(r, installed.ID, testsupport.MemoryListV3Input{Scope: query.Scope})
	if len(fresh.Rows) != 3 || string(fresh.Rows[0].Id) != string(later.Id) || string(fresh.Rows[1].Id) != string(update.Id) || fresh.Rows[1].Pinned || string(fresh.Rows[2].Id) != string(remaining.Id) {
		t.Fatalf("fresh list missed the new order: %s", generatedJSON(t, fresh))
	}
}

func TestMemoryReusesEmbeddingTextAcrossScopes(t *testing.T) {
	const fact = "Prepare releases from the main branch."
	provider := &knowledgeProvider{t: t, toolArguments: `{"query":"publication"}`, referenced: map[string]string{}, retrieved: map[string]string{}}
	upstream := httptest.NewServer(provider)
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection("openai-compatible", "knowledge-model")
	r := poMCPOpen(t, cfg)
	configureKnowledgeProviders(r, upstream.URL+"/v1", "local-embedding-fixture")
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	provider.toolName.Store(r.awaitTool(installed.ID, "memory_search").Name)
	user := mustMemoryAdd(r, memoryAddRequest(r, installed.ID, testsupport.MemoryAddV3Input{
		Scope: testsupport.MemoryAddV3InputScopeUser, Content: fact,
	}), fixtureCommandKey("user-release"))
	project := mustMemoryAdd(r, memoryAddRequest(r, installed.ID, testsupport.MemoryAddV3Input{
		Scope: testsupport.MemoryAddV3InputScopeProject, Cwd: cfg.defaultWorkspacePath, Content: fact,
	}), fixtureCommandKey("project-release"))

	search := func(key, projectText string) {
		t.Helper()
		provider.toolOutput.Store("")
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
			Title: key, WorkspaceID: testWorkspaceID(t, r.api, cfg.defaultWorkspacePath),
		}}, fixtureCommandKey("session-"+key)).(*protocol.SessionInfo)
		r.runText(session.ID, "How do I publish?", fixtureCommandKey("run-"+key))
		found := provider.toolOutput.Load().(string)
		var result struct {
			Memories []struct {
				ID      string `json:"id"`
				Content string `json:"content"`
			} `json:"memories"`
		}
		if err := json.Unmarshal([]byte(found), &result); err != nil {
			t.Fatalf("search result %q: %v", found, err)
		}
		texts := map[string]string{}
		for _, item := range result.Memories {
			texts[item.ID] = item.Content
		}
		if len(result.Memories) != 2 || texts[string(user.Id)] != fact || texts[string(project.Id)] != projectText {
			t.Fatalf("semantic search lost a memory: %s", found)
		}
	}
	search("original", fact)
	if count := provider.timesEmbedded(fact); count != 1 {
		t.Fatalf("sent the same text to the embedding provider %d times, want once", count)
	}
	updated := "Use the signed distribution."
	edit := memoryRequest(r, installed.ID, testsupport.MemoryUpdateV3Method, testsupport.MemoryUpdateV3Input{
		Id: testsupport.MemoryUpdateV3InputItemID(project.Id), ExpectedRevision: project.Revision, Content: &updated,
	})
	pluginOutput[testsupport.MemoryUpdateV3Output](r, edit, fixtureCommandKey("edit-project-release"))
	pin := memoryRequest(r, installed.ID, testsupport.MemoryUpdateV3Method, testsupport.MemoryUpdateV3Input{
		Id: testsupport.MemoryUpdateV3InputItemID(user.Id), ExpectedRevision: user.Revision, Pinned: new(true),
	})
	pluginOutput[testsupport.MemoryUpdateV3Output](r, pin, fixtureCommandKey("pin-user-release"))
	search("edited", updated)
	if old, next := provider.timesEmbedded(fact), provider.timesEmbedded(updated); old != 1 || next != 1 {
		t.Fatalf("provider got the original text %d times and the edited text %d times, want once each", old, next)
	}
}

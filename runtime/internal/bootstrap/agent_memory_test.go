package bootstrap

import (
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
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
		Id: string(item.Id), ExpectedRevision: item.Revision, Content: &content, Pinned: &pinned,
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
	update := testsupport.MemoryUpdateV3Input{Id: string(selected.Id), ExpectedRevision: selected.Revision, Pinned: new(true)}
	pin := memoryRequest(r, installed.ID, testsupport.MemoryUpdateV3Method, update)
	pinned := pluginOutput[testsupport.MemoryUpdateV3Output](r, pin, fixtureCommandKey("pin"))
	remaining := add("remaining")
	query := testsupport.MemoryListV3Input{Scope: testsupport.MemoryListV3InputScopeUser, Limit: generatedNumber(t, "1")}
	first := readMemoryPage(r, installed.ID, query)
	if len(first.Rows) != 1 || string(first.Rows[0].Id) != update.Id || !first.Rows[0].Pinned || first.NextCursor == "" {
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
	if len(fresh.Rows) != 3 || string(fresh.Rows[0].Id) != string(later.Id) || string(fresh.Rows[1].Id) != update.Id || fresh.Rows[1].Pinned || string(fresh.Rows[2].Id) != string(remaining.Id) {
		t.Fatalf("fresh list missed the new order: %s", generatedJSON(t, fresh))
	}
}

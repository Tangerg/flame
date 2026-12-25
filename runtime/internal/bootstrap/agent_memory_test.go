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
	source := installedServerKey(installed.ID, "memory")
	r.poMCPTools(&source, memoryToolsReady)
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
	r.poMCPTools(&source, memoryToolsReady)
	page := readMemoryPage(r, installed.ID, testsupport.MemoryListV3Input{Scope: testsupport.MemoryListV3InputScopeProject, Cwd: cfg.defaultWorkspacePath})

	if len(page.Rows) != 1 || generatedJSON(t, page.Rows[0]) != generatedJSON(t, edited) {
		t.Fatalf("restart lost user correction=%+v", page.Rows)
	}
	replay := mustMemoryAdd(r, memoryAddRequest(r, installed.ID, fact), fixtureCommandKey("add-memory"))
	if replay.Id != item.Id {
		t.Fatalf("command replay created another memory=%+v", replay)
	}
}

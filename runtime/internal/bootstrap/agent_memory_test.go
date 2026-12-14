package bootstrap

import (
	"path/filepath"
	"testing"

	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMemoryEditSurvivesBackendAndRuntimeRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	source := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "memory"}
	r.poMCPTools(&source, memoryToolsReady)
	item := mustMemoryAdd(r, memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeProject, Cwd: cfg.defaultWorkspacePath, Content: "original fact"}), "add-memory")
	content := "user correction"
	pinned := true
	request := r.selectedRequest("memory", memorycontract.CapabilityJSON, memorycontract.UpdateV3Method, memorycontract.UpdateV3Input{
		Id: string(item.Id), ExpectedRevision: item.Revision, Content: &content, Pinned: &pinned,
	})
	edited := pluginOutput[memorycontract.UpdateV3Output](r, request, "edit-memory")
	if string(edited.Id) != string(item.Id) || edited.Content != content || !edited.Pinned || edited.Origin != memorycontract.UpdateV3OutputOriginUser || edited.Status != memorycontract.UpdateV3OutputStatusActive || string(edited.CreatedAt) != string(item.CreatedAt) {
		t.Fatalf("edited memory=%+v", edited)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(&source, memoryToolsReady)
	page := readMemoryPage(r, memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeProject, Cwd: cfg.defaultWorkspacePath})

	if len(page.Rows) != 1 || generatedJSON(t, page.Rows[0]) != generatedJSON(t, edited) {
		t.Fatalf("restart lost user correction=%+v", page.Rows)
	}
	replay := mustMemoryAdd(r, memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeProject, Cwd: cfg.defaultWorkspacePath, Content: "original fact"}), "add-memory")
	if replay.Id != item.Id {
		t.Fatalf("command replay created another memory=%+v", replay)
	}
}

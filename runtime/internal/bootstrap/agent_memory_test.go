package bootstrap

import (
	json "encoding/json/v2"
	"path/filepath"
	"testing"

	memorycontract "github.com/Tangerg/flame/packages/go-sdk/plugin/memory"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
)

func TestMemoryEditSurvivesBackendAndRuntimeRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	source := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "memory"}
	r.poMCPTools(&source, memoryToolsReady)
	item := mustMemoryAdd(r, memoryAddRequest(r, memorycontract.AddInput{Scope: memorycontract.AddInputScopeProject, Cwd: cfg.defaultWorkspacePath, Content: "original fact"}), "add-memory")
	content := "user correction"
	pinned := true
	request, err := memoryQuery(r, memorycontract.ListInput{Scope: memorycontract.ListInputScopeProject, Cwd: cfg.defaultWorkspacePath})
	if err != nil {
		t.Fatal(err)
	}
	input, err := json.Marshal(memorycontract.UpdateInput{Id: string(item.Id), ExpectedRevision: item.Revision, Content: &content, Pinned: &pinned})
	if err != nil {
		t.Fatal(err)
	}
	request.Route.Method, request.Input = memorycontract.UpdateV3Method, string(input)
	reply := r.must(delivery.PluginsCall, request, "edit-memory").(*protocol.CallPluginResponse)
	var edited memorycontract.UpdateV3OutputContractItem
	if err := json.Unmarshal([]byte(reply.Output), &edited); err != nil {
		t.Fatal(err)
	}
	if string(edited.Id) != string(item.Id) || edited.Content != content || !edited.Pinned || edited.Origin != memorycontract.UpdateV3OutputContractItemOriginUser || edited.Status != memorycontract.UpdateV3OutputContractItemStatusActive || string(edited.CreatedAt) != string(item.CreatedAt) {
		t.Fatalf("edited memory=%+v", edited)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(&source, memoryToolsReady)
	page := readMemoryPage(r, memorycontract.ListInput{Scope: memorycontract.ListInputScopeProject, Cwd: cfg.defaultWorkspacePath})

	if len(page.Data) != 1 || generatedJSON(t, page.Data[0]) != generatedJSON(t, edited) {
		t.Fatalf("restart lost user correction=%+v", page.Data)
	}
	replay := mustMemoryAdd(r, memoryAddRequest(r, memorycontract.AddInput{Scope: memorycontract.AddInputScopeProject, Cwd: cfg.defaultWorkspacePath, Content: "original fact"}), "add-memory")
	if replay.Id != item.Id {
		t.Fatalf("command replay created another memory=%+v", replay)
	}
}

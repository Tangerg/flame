package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestMissingOwnerReceiptNeverResubmitsAnUnconfirmedCommand(t *testing.T) {
	source, _ := probeFirstParty(t, "memory", messageFault{method: "flame.memory/add.v3", mode: "request"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, source)
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "memory"}
	r.poMCPTools(server, memoryToolsReady)
	request := memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "must not be silently resubmitted"})
	invoke := func() protocol.Failure {
		return r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{IdempotencyKey: "uncertain", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}}).Failure
	}
	if failure := invoke(); failure == nil {
		t.Fatal("lost request appeared successful")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server, memoryToolsReady)
	if failure := invoke(); !errors.Is(failure, protocol.ErrInternalError) {
		t.Fatalf("missing receipt was settled or resubmitted: %v", failure)
	}
	page := readMemoryPage(r, memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser})
	if len(page.Data) != 0 {
		t.Fatalf("receipt lookup executed the original mutation: %+v", page.Data)
	}
	assertUnresolvedInstallationIsHeld(t, r, installed)
}

func stageCommandReplacement(t *testing.T, r *poMCPRuntime, installed *protocol.PluginInstallation, source string) *protocol.PluginInstallation {
	t.Helper()
	candidate := filepath.Join(t.TempDir(), "candidate")
	if err := os.CopyFS(candidate, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(candidate, "plugin.json")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, candidate)
	receipt := r.must(delivery.PluginsStage, protocol.StagePluginRequest{InstallationID: installed.ID, Source: candidate}, "stage-candidate").(*protocol.PluginReleaseRef)
	staged := r.pluginInstallation(installed.ID)
	if receipt.InstallationID != installed.ID || staged.Staged == nil || staged.Staged.Digest != receipt.Digest || staged.Staged.Digest == installed.Selected.Digest {
		t.Fatal("fixture did not stage distinct bytes")
	}
	return staged
}

func TestObservedCommandNeverRetargetsToReplacementProvider(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	source := filepath.Join(firstPartyPackages, "memory")
	first := poMCPActivate(r, source)
	server := func(id string) *protocol.MCPServerID {
		return &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: id}, Name: "memory"}
	}
	r.poMCPTools(server(first.ID), memoryToolsReady)
	request := memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "original provider's fact"})
	r.must(delivery.PluginsCall, request, "original-command")
	r.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: first.ID}, "uninstall-observed")
	second := r.installAndInspect(source, "replacement-install")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: second.ID, Enabled: true}, "replacement-enable")
	r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{Role: "memory", InstallationID: second.ID, Contribution: "memory-provider"}, "replacement-provider")
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server(second.ID), memoryToolsReady)
	replay := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{IdempotencyKey: "original-command", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
	if !errors.Is(replay.Failure, protocol.ErrInternalError) {
		t.Fatalf("old identity adopted replacement provider: %v", replay.Failure)
	}
	page := readMemoryPage(r, memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser})
	if len(page.Data) != 0 {
		t.Fatalf("old command mutated replacement owner: %+v", page.Data)
	}
	created := mustMemoryAdd(r, memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "original provider's fact"}), "new-command")
	page = readMemoryPage(r, memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser})
	if len(page.Data) != 1 || generatedJSON(t, page.Data[0]) != generatedJSON(t, created) {
		t.Fatalf("new command did not use replacement owner: %+v", page.Data)
	}
}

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
	server := new(installedServerKey(installed.ID, "memory"))
	r.poMCPTools(server, memoryToolsReady)
	request := memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "must not be silently resubmitted"})
	invoke := func() protocol.Failure {
		return r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("uncertain")}).Failure
	}
	if failure := invoke(); failure == nil {
		t.Fatal("lost request appeared successful")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server, memoryToolsReady)
	if failure := invoke(); !errors.Is(failure, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("missing receipt was settled or resubmitted: %v", failure)
	}
	page := readMemoryPage(r, memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser})
	if len(page.Rows) != 0 {
		t.Fatalf("receipt lookup executed the original mutation: %+v", page.Rows)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), "disable-without-receipt")
	r = reopenPluginRuntime(t, r, &cfg)
	query := protocol.GetCommandRequest{Key: fixtureCommandKey("uncertain"), IncludeResult: new(false)}
	lookup := r.must(delivery.CommandsGet, query, "").(*protocol.CommandLookup)
	if lookup.Outcome != protocol.DecisionUnconfirmed || lookup.Decision != nil {
		t.Fatalf("absence after withdrawal became an outcome: %+v", lookup)
	}
	assertUnresolvedInstallationIsHeld(t, r, installed, protocol.ErrEffectUnresolved)
}

func rebuildPackage(t *testing.T, candidate string) {
	t.Helper()
	manifest := filepath.Join(candidate, "plugin.json")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, candidate)
}

func stageCommandReplacement(t *testing.T, r *poMCPRuntime, installed *installedFixture, source string) *installedFixture {
	t.Helper()
	candidate := filepath.Join(t.TempDir(), "candidate")
	if err := os.CopyFS(candidate, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	rebuildPackage(t, candidate)
	receipt := r.must(delivery.PluginsStage, r.stage(installed.ID, candidate), fixtureCommandKey("stage-candidate")).(*protocol.PluginInstallation)
	staged := r.pluginInstallation(installed.ID)
	if receipt.ID != installed.ID || staged.Staged == nil || staged.Staged.Digest != receipt.Staged.Digest || staged.Staged.Digest == installed.Selected.Digest {
		t.Fatal("fixture did not stage distinct bytes")
	}
	return staged
}

func TestObservedCommandNeverRetargetsToReplacementProvider(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	source := filepath.Join(firstPartyPackages, "memory")
	first := poMCPActivate(r, source)
	server := func(id string) *string {
		return new(installedServerKey(id, "memory"))
	}
	r.poMCPTools(server(first.ID), memoryToolsReady)
	request := memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "original provider's fact"})
	r.must(delivery.PluginsCall, request, fixtureCommandKey("original-command"))
	r.must(delivery.PluginsSetEnablement, r.enablement(first.ID, false), "disable-before-uninstall")
	r.must(delivery.PluginsUninstall, r.retiredInstallation(first.ID), fixtureCommandKey("uninstall-observed"))
	second := r.installAndInspect(source, fixtureCommandKey("replacement-install"))
	r.must(delivery.PluginsSetEnablement, r.enablement(second.ID, true), fixtureCommandKey("replacement-enable"))
	r.must(delivery.BindingsChoose, r.choose("memory", second.ID, "memory-provider"), fixtureCommandKey("replacement-provider"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server(second.ID), memoryToolsReady)
	replay := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("original-command")})
	if !errors.Is(replay.Failure, protocol.ErrSourceChanged) {
		t.Fatalf("old identity adopted replacement provider: %v", replay.Failure)
	}
	lookup := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: fixtureCommandKey("original-command")}, "").(*protocol.CommandLookup)
	if lookup.State != "accepted" || lookup.Receipt == nil || !lookup.Receipt.MatchesPlugin(request.InvocationTarget) || lookup.Body == nil || lookup.Body.State != "redacted" || lookup.Decision != nil {
		t.Fatalf("withdrawn owner exposed or changed its receipt: %+v", lookup)
	}
	page := readMemoryPage(r, memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser})
	if len(page.Rows) != 0 {
		t.Fatalf("old command mutated replacement owner: %+v", page.Rows)
	}
	created := mustMemoryAdd(r, memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "original provider's fact"}), fixtureCommandKey("new-command"))
	page = readMemoryPage(r, memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser})
	if len(page.Rows) != 1 || generatedJSON(t, page.Rows[0]) != generatedJSON(t, created) {
		t.Fatalf("new command did not use replacement owner: %+v", page.Rows)
	}
}

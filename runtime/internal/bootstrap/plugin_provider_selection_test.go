package bootstrap

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestProviderChoiceDoesNotFollowEnablementAndNeverRetargetsOriginalCommand(t *testing.T) {
	loss, evidence := probeFirstParty(t, "memory", messageFault{method: "flame.memory/add.v3", mode: "response"})
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	install := func(source, key string) *installedFixture {
		value := r.installAndInspect(source, fixtureCommandKey(key+"-install"))
		r.must(delivery.PluginsSetEnablement, r.enablement(value.ID, true), fixtureCommandKey(key+"-enable"))
		return r.pluginInstallation(value.ID)
	}
	first := install(loss, "first")
	second := install(filepath.Join(firstPartyPackages, "memory"), "second")
	server := func(value *installedFixture) *string {
		return new(installedServerKey(value.ID, "memory"))
	}
	r.poMCPTools(server(first), memoryToolsReady)
	r.poMCPTools(server(second), memoryToolsReady)
	choice := r.role("memory")
	if choice.Choice != nil || len(choice.Candidates) != 2 {
		t.Fatalf("expected two unselected memory candidates, got %+v", choice)
	}
	wrong := first.source("memory-provider")
	wrong.ContributionID = "another"
	for _, invalid := range []protocol.ChooseRoleRequest{
		{Role: "schedules", Version: choice.Version, Selected: new(first.source("memory-provider"))},
		{Role: "memory", Version: choice.Version, Selected: &wrong},
	} {
		r.mustFail(delivery.BindingsChoose, invalid, rand.Text(), protocol.ErrRoleInvalid)
	}
	if current := r.role("memory"); current.Choice != nil || current.Version != choice.Version {
		t.Fatalf("refused choice changed configuration: %+v", current)
	}
	choose := func(value *installedFixture, key string) {
		r.must(delivery.BindingsChoose, r.choose("memory", value.ID, "memory-provider"), key)
	}
	choose(first, fixtureCommandKey("choose-first"))
	request := memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "original owner's fact"})
	if result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("uncertain")}); result.Failure == nil {
		t.Fatal("lost response became confirmed")
	}
	if _, err := os.Stat(evidence); err != nil {
		t.Fatalf("no committed response witnessed: %v", err)
	}
	choose(second, fixtureCommandKey("choose-second"))
	assertUnresolvedInstallationIsHeld(t, r, first, protocol.ErrEffectUnresolved)
	r = reopenPluginRuntime(t, r, &cfg)
	assertUnresolvedInstallationIsHeld(t, r, first, protocol.ErrEffectUnresolved)
	r.poMCPTools(server(first), memoryToolsReady)
	r.must(delivery.PluginsCall, request, fixtureCommandKey("uncertain"))
	r.poMCPTools(server(second), memoryToolsReady)
	page := readMemoryPage(r, memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser})
	if len(page.Rows) != 0 {
		t.Fatalf("original recovery mutated selected replacement: %+v", page.Rows)
	}
	r.must(delivery.PluginsCall, memoryAddRequest(r, memorycontract.AddV3Input{Scope: memorycontract.AddV3InputScopeUser, Content: "selected owner's fact"}), fixtureCommandKey("new-command"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server(second), memoryToolsReady)
	page = readMemoryPage(r, memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser})
	if len(page.Rows) != 1 || page.Rows[0].Content != "selected owner's fact" {
		t.Fatalf("restart changed provider choice or private data: %+v", page.Rows)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(second.ID, false), fixtureCommandKey("disable-selected"))
	choice = r.role("memory")
	if choice.Choice == nil || choice.Choice.InstallationID != second.ID || choice.Resolved != nil || choice.Availability != protocol.BindingDisabled || len(choice.Candidates) != 1 {
		t.Fatalf("availability changed composition: %+v", choice)
	}
	clear := protocol.ChooseRoleRequest{Role: choice.Role, Version: choice.Version, Selected: nil}
	cleared := r.must(delivery.BindingsChoose, clear, fixtureCommandKey("clear-role")).(*protocol.Role)
	if cleared.Choice != nil || cleared.Version == choice.Version {
		t.Fatalf("clear did not advance the role: %+v", cleared)
	}
	r.mustFail(delivery.BindingsChoose, clear, fixtureCommandKey("stale-clear"), protocol.ErrSourceChanged)
	r = reopenPluginRuntime(t, r, &cfg)
	if restored := r.role("memory"); restored.Choice != nil || restored.Version != cleared.Version {
		t.Fatalf("empty choice lost its revision: %+v", restored)
	}
}

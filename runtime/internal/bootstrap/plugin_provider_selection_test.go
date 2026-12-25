package bootstrap

import (
	"crypto/rand"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestProviderChoiceDoesNotFollowEnablementAndNeverRetargetsOriginalCommand(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	install := func(key string) *installedFixture {
		value := r.installAndInspect(filepath.Join(firstPartyPackages, "memory"), fixtureCommandKey(key+"-install"))
		r.must(delivery.PluginsSetEnablement, r.enablement(value.ID, true), fixtureCommandKey(key+"-enable"))
		return r.pluginInstallation(value.ID)
	}
	first, second := install("first"), install("second")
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
	r.must(delivery.PluginsCall, request, fixtureCommandKey("original"))
	choose(second, fixtureCommandKey("choose-second"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server(first), memoryToolsReady)
	r.must(delivery.PluginsCall, request, fixtureCommandKey("original"))
	r.poMCPTools(server(second), memoryToolsReady)
	page := readMemoryPage(r, memorycontract.ListV3Input{Scope: memorycontract.ListV3InputScopeUser})
	if len(page.Rows) != 0 {
		t.Fatalf("a repeated command changed the selected replacement: %+v", page.Rows)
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

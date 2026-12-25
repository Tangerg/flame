package bootstrap

import (
	"crypto/rand"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestProviderChoiceDoesNotFollowEnablementAndNeverRetargetsOriginalCommand(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	install := func(key string) *installedFixture {
		value := r.installAndInspect(filepath.Join(firstPartyPackages, "schedules"), fixtureCommandKey(key+"-install"))
		r.must(delivery.PluginsSetEnablement, r.enablement(value.ID, true), fixtureCommandKey(key+"-enable"))
		return r.pluginInstallation(value.ID)
	}
	first, second := install("first"), install("second")
	server := func(value *installedFixture) *string {
		return new(installedServerKey(value.ID, "schedules"))
	}
	r.poMCPTools(server(first), scheduleToolsReady)
	r.poMCPTools(server(second), scheduleToolsReady)
	choice := r.role("schedules")
	if choice.Choice != nil || len(choice.Candidates) != 2 {
		t.Fatalf("expected two unselected schedule candidates, got %+v", choice)
	}
	wrong := first.source("schedules-provider")
	wrong.ContributionID = "another"
	for _, invalid := range []protocol.ChooseRoleRequest{
		{Role: pluginsdk.FeedbackReference, Version: choice.Version, Selected: new(first.source("schedules-provider"))},
		{Role: "schedules", Version: choice.Version, Selected: &wrong},
	} {
		r.mustFail(delivery.BindingsChoose, invalid, rand.Text(), protocol.ErrRoleInvalid)
	}
	if current := r.role("schedules"); current.Choice != nil || current.Version != choice.Version {
		t.Fatalf("refused choice changed configuration: %+v", current)
	}
	choose := func(value *installedFixture, key string) {
		r.must(delivery.BindingsChoose, r.choose("schedules", value.ID, "schedules-provider"), key)
	}
	create := func(title string) protocol.CallPluginRequest {
		return scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{Title: title, Instructions: "Inspect progress.", Cron: "0 0 1 1 *", TimeZone: "UTC", Cwd: cfg.defaultWorkspacePath})
	}
	choose(first, fixtureCommandKey("choose-first"))
	request := create("original owner's schedule")
	r.must(delivery.PluginsCall, request, fixtureCommandKey("original"))
	choose(second, fixtureCommandKey("choose-second"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server(first), scheduleToolsReady)
	r.must(delivery.PluginsCall, request, fixtureCommandKey("original"))
	r.poMCPTools(server(second), scheduleToolsReady)
	page := readSchedulePage(r)
	if len(page.Rows) != 0 {
		t.Fatalf("a repeated command changed the selected replacement: %+v", page.Rows)
	}
	r.must(delivery.PluginsCall, create("selected owner's schedule"), fixtureCommandKey("new-command"))
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server(second), scheduleToolsReady)
	page = readSchedulePage(r)
	if len(page.Rows) != 1 || page.Rows[0].Title != "selected owner's schedule" {
		t.Fatalf("restart changed provider choice or private data: %+v", page.Rows)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(second.ID, false), fixtureCommandKey("disable-selected"))
	choice = r.role("schedules")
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
	if restored := r.role("schedules"); restored.Choice != nil || restored.Version != cleared.Version {
		t.Fatalf("empty choice lost its revision: %+v", restored)
	}
}

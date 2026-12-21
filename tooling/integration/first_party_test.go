package integration

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"iter"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/tooling/internal/firstparty"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	flameruntime "github.com/Tangerg/flame/runtime"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func TestFirstPartyInitializationAndRestartPreserveUserDecisions(t *testing.T) {
	t.Setenv("FLAME_PROVIDER", "anthropic")
	t.Setenv("FLAME_MODEL", "claude-opus-5")
	t.Setenv("FLAME_A2A_AGENTS", "")
	t.Setenv("FLAME_A2A_RPC_ORIGINS", "")
	cfg := flameruntime.Config{DataDirectory: disttest.TempDirectory(t), UserHomePath: disttest.TempDirectory(t), ConfigDirectories: []string{disttest.TempDirectory(t)}}
	open := func() *flameruntime.Runtime {
		t.Helper()
		current, err := flameruntime.Open(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		return current
	}
	current := open()
	restart := func() {
		t.Helper()
		if err := current.Close(); err != nil {
			t.Fatal(err)
		}
		current = open()
	}
	t.Cleanup(func() {
		if err := current.Close(); err != nil {
			t.Error(err)
		}
	})
	initial := installations(t, current)
	deployment, _, err := localruntime.CurrentDistribution()
	if err != nil {
		t.Fatal(err)
	}
	directory := deployment.PluginDirectory()
	data, err := os.ReadFile(filepath.Join(directory, "preset.json"))
	if err != nil {
		t.Fatal(err)
	}
	var preset struct {
		Packages map[string]bool `json:"packages"`
	}
	if err := json.Unmarshal(data, &preset); err != nil {
		t.Fatal(err)
	}
	if len(initial) != len(preset.Packages) {
		t.Fatalf("default catalog installed %d of %d supplied packages", len(initial), len(preset.Packages))
	}
	expected := map[string]bool{}
	for source, enabled := range preset.Packages {
		body, err := os.ReadFile(filepath.Join(directory, source, "plugin.json"))
		if err != nil {
			t.Fatal(err)
		}
		var manifest struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(body, &manifest); err != nil {
			t.Fatal(err)
		}
		expected[manifest.Name] = enabled
	}
	installed := map[string]protocol.PluginInstallation{}
	releases := map[string]protocol.Release{}
	backends := map[backendKey]protocol.MCPServerState{}
	for _, item := range initial {
		name := item.Selected.Name
		installed[name] = item
		release, err := current.GetPluginRelease(t.Context(), protocol.ReleaseID{InstallationID: item.ID, Release: item.Selected.Digest})
		if err != nil {
			t.Fatal(err)
		}
		releases[item.ID] = *release
		enabled, declared := expected[name]
		if !declared || item.Source.Kind != protocol.PackageCatalog || item.Source.CatalogID != "distribution" || item.Source.EntryID != name || item.Source.SHA256 != item.Selected.Digest {
			t.Fatalf("unexpected or duplicate installation from %+v", item.Source)
		}
		delete(expected, name)
		presentation := protocol.PluginPresentationWithheld
		if enabled {
			presentation = protocol.PluginPresentationAdmitted
		}
		if item.Enabled != enabled || item.Presentation != presentation {
			t.Fatalf("%s enabled = %t, presentation = %s; want %t, %s", name, item.Enabled, item.Presentation, enabled, presentation)
		}
		status := protocol.MCPServerReady
		switch name {
		case "flame.feedback", "flame.goals", "flame.guardrails", "flame.hooks",
			"flame.modelrouter", "flame.plans", "flame.trajectory":
			status = protocol.MCPServerDisconnected
		}
		if !enabled {
			status = protocol.MCPServerDisabled
		}
		for _, server := range release.Servers {
			backends[backendKey{item.ID, server.ID}] = status
		}
	}
	gallery := installed["flame.icon-gallery"]
	if len(releases[gallery.ID].Components) != 1 {
		t.Fatalf("gallery release is absent: %+v", gallery)
	}
	component := releases[gallery.ID].Components[0]
	readGallery := protocol.PluginAssetRequest{
		ReleaseID:   releases[gallery.ID].ReleaseID,
		ComponentID: component.ID,
		Path:        component.Entry,
	}
	setEnabled := func(item protocol.PluginInstallation, enabled bool) protocol.PluginInstallation {
		t.Helper()
		next, err := current.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{
			ReleaseID: protocol.ReleaseID{InstallationID: item.ID, Release: item.Selected.Digest}, Version: item.Version, Enabled: enabled,
		}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
		if err != nil || next == nil || next.Enabled != enabled || next.ID != item.ID || next.Selected.Digest != item.Selected.Digest {
			t.Fatalf("set %s enabled=%t: %+v, %v", item.Selected.Name, enabled, next, err)
		}
		return *next
	}
	disabledGallery := setEnabled(gallery, false)
	if _, err := current.ReadPluginAsset(t.Context(), readGallery); !errors.Is(err, protocol.ErrAssetForbidden) {
		t.Fatalf("disabled gallery component could be read: %v", err)
	}
	memory, diagnostics, usage := installed["flame.memory"], installed["flame.diagnostics"], installed["flame.usage"]
	scheduling, reports := installed["flame.schedules"], installed["flame.usagereports"]
	for _, item := range []protocol.PluginInstallation{
		memory, scheduling, reports, installed["flame.providers"], installed["flame.mcp"], installed["flame.hooks"], installed["flame.skills"],
	} {
		if len(releases[item.ID].TerminalViews) != 1 || len(releases[item.ID].Diagnostics) != 0 {
			t.Fatalf("%s terminal views = %+v, diagnostics = %+v", item.Selected.Name, releases[item.ID].TerminalViews, releases[item.ID].Diagnostics)
		}
	}
	for _, item := range []protocol.PluginInstallation{memory, diagnostics, usage} {
		if item.ID == "" || !slices.ContainsFunc(releases[item.ID].Components, func(component protocol.PluginClientComponent) bool { return component.Placement == "workspaceView" }) {
			t.Fatalf("required workspace page is absent: %+v", item)
		}
	}
	for name, placement := range map[string]extension.ComponentPlacement{
		"flame.coding-prompts":      extension.ComponentPlacementSharedClientEffect,
		"flame.conversation-search": extension.ComponentPlacementTranscriptSearch,
		"flame.custom-theme-editor": extension.ComponentPlacementCustomThemeEditor,
		"flame.goals":               extension.ComponentPlacementGoalEditor,
		"flame.selection-quote":     extension.ComponentPlacementSharedClientEffect,
		"flame.turn-navigation":     extension.ComponentPlacementTranscriptRail,
	} {
		item := installed[name]
		if item.ID == "" || len(releases[item.ID].Diagnostics) != 0 ||
			!slices.ContainsFunc(releases[item.ID].Components, func(component protocol.PluginClientComponent) bool {
				return component.Placement == placement
			}) {
			t.Fatalf("%s did not publish its optional conversation component: %+v", name, item)
		}
	}
	if scheduling.ID == "" {
		t.Fatal("default schedule backend is absent")
	}
	waitForDefaultBackends(t, current, backends)
	session, err := current.CreateSession(t.Context(), protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Distribution verification"}}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	export, err := current.ExportHistory(t.Context(), protocol.ExportHistoryRequest{SessionKey: session.Key(), Format: protocol.ExportMarkdown}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	body, err := current.ReadContent(t.Context(), export.File.Ref)
	if err != nil || !strings.Contains(string(body), session.Title) {
		t.Fatalf("first on-demand Markdown export: %+v, %v", export, err)
	}
	for id := range backends {
		if id.installation == installed["flame.trajectory"].ID {
			backends[id] = protocol.MCPServerReady
		}
	}
	waitForDefaultBackends(t, current, backends)
	checkUsageReportsList(t, current, releases[reports.ID])
	contract, err := plugincontract.ParseCapability([]byte(firstparty.SchedulesCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	input, err := json.Marshal(firstparty.SchedulesListV2Input{})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := current.CallPlugin(t.Context(), protocol.CallPluginRequest{
		InvocationTarget: protocol.InvocationTarget{Source: requiredSource(t, releases[scheduling.ID], "schedules-provider", contract), Operation: firstparty.SchedulesListV2Method, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: scheduling.ID}},
		Input:            input,
	}, protocol.CommandOptions{})
	if err != nil || reply == nil {
		t.Fatalf("default schedule backend: %+v, %v", reply, err)
	}
	var schedules firstparty.SchedulesListV2Output
	if err := json.Unmarshal([]byte(reply.Output), &schedules); err != nil || len(schedules.Rows) != 0 {
		t.Fatalf("default schedules: %+v, %v", schedules, err)
	}
	setEnabled(memory, false)
	setEnabled(usage, false)
	setEnabled(disabledGallery, true)
	diagnostics = setEnabled(diagnostics, false)
	if _, err := current.UninstallPlugin(t.Context(), protocol.UninstallPluginRequest{InstallationID: diagnostics.ID, Version: diagnostics.Version}, protocol.CommandOptions{IdempotencyKey: rand.Text()}); err != nil {
		t.Fatal(err)
	}
	restart()
	restarted := installations(t, current)
	if _, err := current.ReadPluginAsset(t.Context(), readGallery); !errors.Is(err, protocol.ErrAssetForbidden) {
		t.Fatalf("restart allowed loading a module without a use: %v", err)
	}
	if len(restarted) != len(initial)-1 {
		t.Fatalf("restart restored an uninstalled default: %d", len(restarted))
	}
	for _, item := range restarted {
		if installed[item.Selected.Name].ID != item.ID {
			t.Fatal("restart duplicated a default installation")
		}
		if item.ID == gallery.ID && (!item.Enabled || item.Selected.Digest != readGallery.Release) {
			t.Fatal("restart lost the user-enabled gallery")
		}
		if (item.ID == memory.ID || item.ID == usage.ID) && item.Enabled {
			t.Fatalf("restart reenabled %s", item.Selected.Name)
		}
	}
	for i, item := range restarted {
		restarted[i] = setEnabled(item, false)
	}
	// Disable fences new calls. A clean shutdown joins the retiring backends
	// before we exercise removal with the original acknowledged versions.
	restart()
	disabled := installations(t, current)
	if len(disabled) != len(restarted) {
		t.Fatalf("restart after disable found %d installations, want %d", len(disabled), len(restarted))
	}
	for _, item := range disabled {
		if item.Enabled {
			t.Fatalf("restart reenabled %s before uninstall", item.Selected.Name)
		}
	}
	for _, item := range restarted {
		if _, err := current.UninstallPlugin(t.Context(), protocol.UninstallPluginRequest{InstallationID: item.ID, Version: item.Version}, protocol.CommandOptions{IdempotencyKey: rand.Text()}); err != nil {
			t.Fatalf("uninstall %s: %v", item.Selected.Name, err)
		}
	}
	restart()
	empty := installations(t, current)
	if len(empty) != 0 {
		t.Fatalf("restart restored deliberately removed defaults: %v", empty)
	}
	if err := current.Close(); err != nil {
		t.Fatal(err)
	}
	layout, err := localruntime.DataDirectoryAt(cfg.DataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	database := layout.DatabasePath()
	for _, path := range []string{database, database + "-wal", database + "-shm"} {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	current = open()
	reset := installations(t, current)
	if len(reset) != len(initial) {
		t.Fatalf("empty database did not receive defaults: %v", reset)
	}
}

func checkUsageReportsList(t *testing.T, current *flameruntime.Runtime, reports protocol.Release) {
	t.Helper()
	contract, err := plugincontract.ParseCapability([]byte(firstparty.UsageReportsCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	view := reports.TerminalViews[0]
	if view.List.Method != firstparty.UsageReportsListV2Method {
		t.Fatalf("terminal list uses %q", view.List.Method)
	}
	reply, err := current.CallPlugin(t.Context(), protocol.CallPluginRequest{
		InvocationTarget: protocol.InvocationTarget{Source: requiredSource(t, reports, view.ContributionID, contract), Operation: view.List.Method, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: reports.InstallationID}},
		Input:            []byte("{}"),
	}, protocol.CommandOptions{})
	if err != nil || reply == nil {
		t.Fatalf("terminal archive list: %+v, %v", reply, err)
	}
	var output firstparty.UsageReportsListV2Output
	if err := json.Unmarshal([]byte(reply.Output), &output); err != nil || output.Reports == nil || len(output.Reports) != 0 {
		t.Fatalf("fresh report archive: %+v, %v", output, err)
	}
}

type backendKey struct{ installation, name string }

func waitForDefaultBackends(t *testing.T, current *flameruntime.Runtime, expected map[backendKey]protocol.MCPServerState) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	// Subscribe before the first snapshot so a backend settling during the read still wakes the test.
	_, changes, err := current.WatchRuntime(ctx, protocol.WatchRuntimeRequest{
		Topics: []protocol.Topic{{Name: protocol.TopicMCP}},
	})
	if err != nil {
		t.Fatal(err)
	}
	next, stop := iter.Pull2(changes)
	defer stop()
	for {
		missing := maps.Clone(expected)
		var waiting []backendKey
		var query protocol.ListMCPServersRequest
		for {
			servers, err := current.ListMCPServers(ctx, query)
			if err != nil {
				t.Fatal(err)
			}
			for _, server := range servers.Data {
				if server.Release == nil {
					t.Fatalf("unexpected user-owned backend %q", server.ID)
				}
				key := backendKey{server.Release.InstallationID, server.Name}
				want, found := missing[key]
				if !found {
					t.Fatalf("unexpected or duplicate default backend %v", server.ID)
				}
				delete(missing, key)
				if server.State == protocol.MCPServerFailed || server.State == protocol.MCPServerAuthorizationRequired {
					t.Fatalf("default backend %v failed: %+v", server.ID, server.Problem)
				}
				if want == protocol.MCPServerDisconnected && server.State != want {
					t.Fatalf("default backend %v activated before use: %s", server.ID, server.State)
				}
				if server.State != want {
					waiting = append(waiting, key)
				}
			}
			if servers.NextCursor == "" {
				break
			}
			query.Cursor = servers.NextCursor
		}
		if len(waiting) == 0 && len(missing) == 0 {
			return
		}
		if _, cause, ok := next(); cause != nil || !ok {
			t.Fatalf("default backend subscription ended: waiting for %v, missing %v: %v", waiting, missing, errors.Join(cause, context.Cause(ctx)))
		}
	}
}

func requiredSource(t *testing.T, release protocol.Release, id string, contract *plugincontract.Capability) protocol.Source {
	t.Helper()
	for _, c := range release.Contributions {
		if c.ID == id && c.Source.Contract == contract.Config().Reference && c.Source.ContractDigest == contract.Identity().Digest().String() {
			return c.Source
		}
	}
	t.Fatalf("release %s lost its declared contribution %s", release.Summary.Name, id)
	return protocol.Source{}
}

func installations(t *testing.T, current *flameruntime.Runtime) []protocol.PluginInstallation {
	t.Helper()
	var query protocol.ListPluginsRequest
	var all []protocol.PluginInstallation
	for {
		page, err := current.ListPlugins(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, page.Data...)
		if page.NextCursor == "" {
			return all
		}
		query.Cursor = page.NextCursor
	}
}

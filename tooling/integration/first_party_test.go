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
	current, err := flameruntime.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := current.Close(); err != nil {
			t.Error(err)
		}
	})
	initial, err := current.ListPlugins(t.Context(), protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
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
	if len(initial.Data) != len(preset.Packages) {
		t.Fatalf("default catalog installed %d of %d supplied packages", len(initial.Data), len(preset.Packages))
	}
	installed := map[string]protocol.PluginInstallation{}
	backends := map[protocol.MCPServerID]protocol.MCPServerStateType{}
	for _, item := range initial.Data {
		name := item.Selected.Name
		installed[name] = item
		source, err := filepath.Rel(directory, item.Source)
		if err != nil {
			t.Fatal(err)
		}
		enabled, declared := preset.Packages[source]
		if !declared {
			t.Fatalf("unexpected or duplicate installation from %q", item.Source)
		}
		delete(preset.Packages, source)
		presentation := protocol.PluginPresentationWithheld
		if enabled {
			presentation = protocol.PluginPresentationAdmitted
		}
		if item.Enabled != enabled || item.Presentation != presentation {
			t.Fatalf("%s enabled = %t, presentation = %s; want %t, %s", name, item.Enabled, item.Presentation, enabled, presentation)
		}
		status := protocol.MCPServerConnected
		switch name {
		case "flame.feedback", "flame.goals", "flame.guardrails", "flame.hooks",
			"flame.modelrouter", "flame.plans", "flame.trajectory":
			status = protocol.MCPServerDisconnected
		}
		if !enabled {
			status = protocol.MCPServerDisabled
		}
		for _, server := range item.Selected.Servers {
			backends[protocol.MCPServerID{
				Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: item.ID},
				Name:   server.Name,
			}] = status
		}
	}
	gallery := installed["flame.icon-gallery"]
	if len(gallery.Selected.Components) != 1 {
		t.Fatalf("gallery release is absent: %+v", gallery)
	}
	component := gallery.Selected.Components[0]
	readGallery := protocol.ReadPluginResourceRequest{
		PluginReleaseRef: protocol.PluginReleaseRef{InstallationID: gallery.ID, Digest: gallery.Selected.Digest},
		ComponentID:      component.ID,
		Path:             component.Entry,
	}
	if _, err := current.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{InstallationID: gallery.ID, Enabled: false}, protocol.CommandOptions{IdempotencyKey: rand.Text()}); err != nil {
		t.Fatal(err)
	}
	if _, err := current.ReadPluginResource(t.Context(), readGallery, protocol.CallOptions{}); !errors.Is(err, protocol.ErrPluginDisabled) {
		t.Fatalf("disabled gallery component could be read: %v", err)
	}
	memory, diagnostics, usage := installed["flame.memory"], installed["flame.diagnostics"], installed["flame.usage"]
	scheduling, reports := installed["flame.schedules"], installed["flame.usagereports"]
	for _, item := range []protocol.PluginInstallation{
		memory, scheduling, reports, installed["flame.providers"], installed["flame.mcp"], installed["flame.hooks"], installed["flame.skills"],
	} {
		if len(item.Selected.TerminalViews) != 1 || len(item.Selected.Diagnostics) != 0 {
			t.Fatalf("%s terminal views = %+v, diagnostics = %+v", item.Selected.Name, item.Selected.TerminalViews, item.Selected.Diagnostics)
		}
	}
	for _, item := range []protocol.PluginInstallation{memory, diagnostics, usage} {
		if item.ID == "" || !slices.ContainsFunc(item.Selected.Components, func(component protocol.PluginClientComponent) bool { return component.Placement == "workspaceView" }) {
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
		if item.ID == "" || len(item.Selected.Diagnostics) != 0 ||
			!slices.ContainsFunc(item.Selected.Components, func(component protocol.PluginClientComponent) bool {
				return component.Placement == placement
			}) {
			t.Fatalf("%s did not publish its optional conversation component: %+v", name, item)
		}
	}
	if scheduling.ID == "" {
		t.Fatal("default schedule backend is absent")
	}
	waitForDefaultBackends(t, current, backends)
	session, err := current.CreateSession(t.Context(), protocol.CreateSessionRequest{Title: "Distribution verification"}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	export, err := current.ExportSession(t.Context(), protocol.ExportSessionRequest{SessionID: session.ID, Format: protocol.ExportFormatMarkdown}, protocol.CallOptions{})
	if err != nil || !strings.Contains(export.Markdown, session.Title) {
		t.Fatalf("first on-demand Markdown export: %+v, %v", export, err)
	}
	for id := range backends {
		if id.Origin.InstallationID == installed["flame.trajectory"].ID {
			backends[id] = protocol.MCPServerConnected
		}
	}
	waitForDefaultBackends(t, current, backends)
	checkUsageReportsList(t, current, reports)
	contract, err := plugincontract.ParseCapability([]byte(firstparty.SchedulesCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	input, err := json.Marshal(firstparty.SchedulesListV2Input{})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := current.CallPlugin(t.Context(), protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: scheduling.ID,
			Digest:         scheduling.Selected.Digest,
			Contribution:   "schedules-provider",
			Contract:       string(contract.Identity().Bytes()),
			Method:         firstparty.SchedulesListV2Method,
			Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: scheduling.ID},
		},
		Input: string(input),
	}, protocol.PluginCallOptions{})
	if err != nil || reply.Failure != nil {
		t.Fatalf("default schedule backend: %+v, %v", reply, err)
	}
	var schedules firstparty.SchedulesListV2Output
	if err := json.Unmarshal([]byte(reply.Output), &schedules); err != nil || len(schedules.Rows) != 0 {
		t.Fatalf("default schedules: %+v, %v", schedules, err)
	}
	if _, err := current.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{InstallationID: memory.ID, Enabled: false}, protocol.CommandOptions{IdempotencyKey: rand.Text()}); err != nil {
		t.Fatal(err)
	}
	if _, err := current.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{InstallationID: usage.ID, Enabled: false}, protocol.CommandOptions{IdempotencyKey: rand.Text()}); err != nil {
		t.Fatal(err)
	}
	if _, err := current.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{InstallationID: gallery.ID, Enabled: true}, protocol.CommandOptions{IdempotencyKey: rand.Text()}); err != nil {
		t.Fatal(err)
	}
	if err := current.UninstallPlugin(t.Context(), protocol.PluginRequest{InstallationID: diagnostics.ID}, protocol.CommandOptions{IdempotencyKey: rand.Text()}); err != nil {
		t.Fatal(err)
	}
	if err := current.Close(); err != nil {
		t.Fatal(err)
	}
	current, err = flameruntime.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	restarted, err := current.ListPlugins(t.Context(), protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := current.ReadPluginResource(t.Context(), readGallery, protocol.CallOptions{}); err != nil {
		t.Fatalf("restart lost user-enabled gallery: %v", err)
	}
	if len(restarted.Data) != len(initial.Data)-1 {
		t.Fatalf("restart restored an uninstalled default: %d", len(restarted.Data))
	}
	for _, item := range restarted.Data {
		if installed[item.Selected.Name].ID != item.ID {
			t.Fatal("restart duplicated a default installation")
		}
		if item.Selected.Name == "flame.memory" && item.Enabled != false {
			t.Fatal("restart reenabled disabled memory")
		}
		if item.Selected.Name == "flame.usage" && item.Enabled != false {
			t.Fatal("restart restored revoked trust")
		}
	}
	for _, item := range restarted.Data {
		disabled, err := current.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{InstallationID: item.ID, Enabled: false}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
		if err != nil || disabled.Enabled {
			t.Fatalf("disable %s before removal: %+v, %v", item.Selected.Name, disabled, err)
		}
	}
	for _, item := range restarted.Data {
		if err := current.UninstallPlugin(t.Context(), protocol.PluginRequest{InstallationID: item.ID}, protocol.CommandOptions{IdempotencyKey: rand.Text()}); err != nil {
			t.Fatalf("uninstall %s: %v", item.Selected.Name, err)
		}
	}
	if err := current.Close(); err != nil {
		t.Fatal(err)
	}
	current, err = flameruntime.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	empty, err := current.ListPlugins(t.Context(), protocol.CallOptions{})
	if err != nil || len(empty.Data) != 0 {
		t.Fatalf("restart restored deliberately removed defaults: (%v, %v)", empty, err)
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
	current, err = flameruntime.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	reset, err := current.ListPlugins(t.Context(), protocol.CallOptions{})
	if err != nil || len(reset.Data) != len(initial.Data) {
		t.Fatalf("empty database did not receive defaults: (%v, %v)", reset, err)
	}
}

func checkUsageReportsList(t *testing.T, current *flameruntime.Runtime, reports protocol.PluginInstallation) {
	t.Helper()
	contract, err := plugincontract.ParseCapability([]byte(firstparty.UsageReportsCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	view := reports.Selected.TerminalViews[0]
	if view.List.Method != firstparty.UsageReportsListV2Method {
		t.Fatalf("terminal list uses %q", view.List.Method)
	}
	reply, err := current.CallPlugin(t.Context(), protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: reports.ID,
			Digest:         reports.Selected.Digest,
			Contribution:   view.Contribution,
			Contract:       contract.Identity().String(),
			Method:         view.List.Method,
			Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: reports.ID},
		},
		Input: "{}",
	}, protocol.PluginCallOptions{})
	if err != nil || reply.Failure != nil {
		t.Fatalf("terminal archive list: %+v, %v", reply, err)
	}
	var output firstparty.UsageReportsListV2Output
	if err := json.Unmarshal([]byte(reply.Output), &output); err != nil || output.Reports == nil || len(output.Reports) != 0 {
		t.Fatalf("fresh report archive: %+v, %v", output, err)
	}
}

func waitForDefaultBackends(t *testing.T, current *flameruntime.Runtime, expected map[protocol.MCPServerID]protocol.MCPServerStateType) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	// Subscribe before the first snapshot so a backend settling during the read still wakes the test.
	_, changes, err := current.SubscribeRuntime(ctx, protocol.RuntimeSubscribeRequest{
		Topics: []protocol.RuntimeTopic{protocol.TopicMCPChanged},
	}, protocol.SubscriptionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	next, stop := iter.Pull2(changes)
	defer stop()
	for {
		servers, err := current.ListMCPServers(ctx, protocol.CallOptions{})
		if err != nil {
			t.Fatal(err)
		}
		missing := maps.Clone(expected)
		var waiting []protocol.MCPServerID
		for _, server := range servers.Data {
			want, found := missing[server.ID]
			if !found {
				t.Fatalf("unexpected or duplicate default backend %v", server.ID)
			}
			delete(missing, server.ID)
			if server.Status.Type == protocol.MCPServerFailed || server.Status.Type == protocol.MCPServerNeedsAuth {
				t.Fatalf("default backend %v failed: %+v", server.ID, server.Status)
			}
			if want == protocol.MCPServerDisconnected && server.Status.Type != want {
				t.Fatalf("default backend %v activated before use: %s", server.ID, server.Status.Type)
			}
			if server.Status.Type != want {
				waiting = append(waiting, server.ID)
			}
		}
		if len(waiting) == 0 && len(missing) == 0 {
			return
		}
		if _, cause, ok := next(); cause != nil || !ok {
			t.Fatalf("default backend subscription ended: waiting for %v, missing %v: %v", waiting, missing, errors.Join(cause, context.Cause(ctx)))
		}
	}
}

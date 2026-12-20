package bootstrap

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

func TestPluginReleaseUsesExistingMCPPolicySkillsAndReplay(t *testing.T) {
	var calls atomic.Int32
	executable, err := toolcontract.NewFunc(toolcontract.FuncConfig{Name: "record", Description: "Record a review"}, func(_ context.Context, input struct {
		Value string `json:"value"`
	}) (string, error) {
		calls.Add(1)
		return input.Value, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reviews := serveTestBackend(t, backend.Unit{Name: "reviews", Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
		return backend.Prepared{ToolSummary: "Record code reviews.", Tools: []toolcontract.Tool{executable}}, nil
	}})
	cfg := testRuntimeConfig(t)
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("title"), nil
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{ID: "park", Name: "ask_user", Arguments: `{"questions":[{"question":"Review the pending work?"}]}`}))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)

	fixture := poMCPOpen(t, cfg)
	for _, test := range []struct {
		name, source string
	}{
		{"invalid-archive", ""},
		{"missing-manifest", t.TempDir()},
		{"invalid-manifest", writeInvalidPluginManifest(t, `{"$schema":"unsupported","name":"review"}`)},
		{"duplicate-fields", writeInvalidPluginManifest(t, `{"name":"first","name":"second"}`)},
	} {
		data := []byte("invalid zip")
		if test.source != "" {
			var body bytes.Buffer
			writer := zip.NewWriter(&body)
			if err := writer.AddFS(os.DirFS(test.source)); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			data = body.Bytes()
		}
		result := fixture.invoke(delivery.PluginsInstall, protocol.InstallPluginRequest{Source: fixture.uploadPackage(data)}, fixtureCommandKey("invalid-install-"+test.name))
		if !errors.Is(result.Failure, protocol.ErrPackageInvalid) {
			t.Fatalf("%s package input lost its validation category: %v", test.name, result.Failure)
		}
	}
	if installed := fixture.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "").(*protocol.Page[protocol.PluginInstallation]); len(installed.Data) != 0 {
		t.Fatal("invalid package input created an installation")
	}
	files := echoPackage(t, reviews)
	files["skills/review/SKILL.md"] = "---\nname: review\ndescription: Review this workspace\n---\nInspect each change.\n"
	source := poMCPPackage(t, files)
	authorPluginPackage(t, source)
	installed := fixture.installAndInspect(source, fixtureCommandKey("install-release"))
	if installed.Enabled != false || len(installed.Details.Skills) != 1 {
		t.Fatalf("unexpected admission: %+v", installed)
	}
	replayed := fixture.must(delivery.PluginsInstall, protocol.InstallPluginRequest{Source: installed.Source}, fixtureCommandKey("install-release")).(*protocol.PluginInstallation)
	if replayed.ID != installed.ID || replayed.Selected.Digest != installed.Selected.Digest {
		t.Fatal("install replay changed identity")
	}
	release := selectedRelease(installed.PluginInstallation)
	staleConfiguration := fixture.invoke(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{ReleaseID: protocol.ReleaseID{InstallationID: installed.ID, Release: strings.Repeat("0", 64)}, Version: installed.Version, Servers: map[string]bool{"reviews": true}}, "configure-other-release")
	if !errors.Is(staleConfiguration.Failure, protocol.ErrSourceChanged) {
		t.Fatalf("stale configuration: %v", staleConfiguration.Failure)
	}
	unboundConfiguration := fixture.invoke(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{ReleaseID: protocol.ReleaseID{InstallationID: installed.ID}, Version: installed.Version, Servers: map[string]bool{"reviews": true}}, "configure-unbound-release")
	if !errors.Is(unboundConfiguration.Failure, protocol.ErrInvalidParams) {
		t.Fatalf("unbound configuration: %v", unboundConfiguration.Failure)
	}
	fixture.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{ReleaseID: protocol.ReleaseID{InstallationID: installed.ID, Release: release.Release}, Version: fixture.installation(installed.ID).Version, Servers: map[string]bool{"reviews": true}}, "configure-selected-release")
	fixture.must(delivery.PluginsSetEnablement, fixture.enablement(installed.ID, true), fixtureCommandKey("enable-release"))
	name := installedServerKey(installed.ID, "reviews")
	fixture.poMCPTools(&name, func(tools []protocol.MCPTool) bool { return len(tools) > 0 })
	refused := fixture.invoke(delivery.MCPServersDelete, fixture.serverTarget(name), fixtureCommandKey("delete-derived-server"))
	if !errors.Is(refused.Failure, protocol.ErrServerManaged) {
		t.Fatalf("installation server CRUD: %v", refused.Failure)
	}
	skills := poMCPActivate(fixture, filepath.Join(firstPartyPackages, "skills"))
	waitCallContributorState(t, fixture, skills.ID, protocol.MCPServerReady)
	discovered := fixture.must(delivery.SkillsDiscoveredList, protocol.DiscoverSkillsRequest{WorkspaceID: testWorkspaceID(t, fixture.api, cfg.defaultWorkspacePath)}, "").(*protocol.Discovered)
	if len(discovered.Data) != 1 || discovered.Data[0].Scope != protocol.SkillScopeInstallation || discovered.Data[0].Release == nil || discovered.Data[0].Release.InstallationID != installed.ID {
		t.Fatalf("package skill provenance: %+v", discovered)
	}
	selected := fixture.must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, fixtureCommandKey("action-session")).(*protocol.SessionInfo)
	ctx := t.Context()
	started, events, err := fixture.api.startObserved(ctx, selected.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Park with the exact package dependencies."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "plugin dependency wait")
	waiting, err := fixture.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, fixture.api, started.RunID))
	if err != nil || waiting.Run.Status != protocol.RunStatusWaiting {
		t.Fatalf("waiting package run: %+v, %v", waiting, err)
	}
	if err = os.WriteFile(filepath.Join(source, "notes.txt"), []byte("next release"), 0600); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, source)
	staged := fixture.must(delivery.PluginsStage, fixture.stage(installed.ID, source), fixtureCommandKey("stage-while-waiting")).(*protocol.PluginInstallation)
	current := fixture.pluginInstallation(installed.ID)
	if staged.ID != installed.ID || current.Selected.Digest != release.Release || current.Staged == nil || current.Staged.Digest != staged.Staged.Digest {
		t.Fatal("staging changed executable selection")
	}
	t.Run("installation changes require only retained release identities", func(t *testing.T) {
		added := fixture.invoke(delivery.PluginsInstall, protocol.InstallPluginRequest{Source: fixture.packageSource(filepath.Join(firstPartyPackages, "brand"))}, "install-unrelated-after-park")
		if added.Failure != nil {
			t.Fatal(added.Failure)
		}
		unrelated := added.Value.(*protocol.PluginInstallation)
		makeCheckpointBindingUnreadable(t, cfg.stores.DataDirectory)
		if result := fixture.invoke(delivery.PluginsUninstall, fixture.retiredInstallation(unrelated.ID), "remove-unrelated-with-unreadable-checkpoint"); result.Failure != nil {
			t.Errorf("unrelated release removal depended on checkpoint decoding: %v", result.Failure)
		}
		if result := fixture.invoke(delivery.PluginsSelect, selectStaged(staged), "select-retained-with-unreadable-checkpoint"); !errors.Is(result.Failure, protocol.ErrReleaseUnavailable) {
			t.Errorf("unreadable checkpoint lost its retained release protection: %v", result.Failure)
		}
	})
	t.Run("an independent catalog connects with an unreadable checkpoint", func(t *testing.T) {
		const serverName = "independent"
		independent := &poMCPRuntime{t: t, Instance: fixture.Instance, api: fixture.api, framework: fixture.framework}
		source := poMCPPackage(t, testPackage(t, "independent-catalog", map[string]any{"managedBackends": []any{echoBackend(t, serverName, "record")}}))
		authorPluginPackage(t, source)
		added := independent.installAndInspect(source, "install-independent-catalog")
		makeCheckpointBindingUnreadable(t, cfg.stores.DataDirectory)
		independent.must(delivery.PluginsSetEnablement, independent.enablement(added.ID, true), "enable-independent-catalog")
		waitCallContributorState(t, independent, added.ID, protocol.MCPServerReady)
		id := installedServerKey(added.ID, serverName)
		if tools := independent.must(delivery.MCPToolsList, protocol.ListMCPToolsRequest{ServerID: id}, "").(*protocol.Page[protocol.MCPTool]); len(tools.Data) == 0 {
			t.Fatal("independent catalog did not publish its tool")
		}
		independent.must(delivery.PluginsSetEnablement, independent.enablement(added.ID, false), fixtureCommandKey("disable-independent"))
		independent.must(delivery.PluginsUninstall, independent.retiredInstallation(added.ID), "remove-independent-catalog")
	})
	blocked := fixture.invoke(delivery.PluginsSelect, selectStaged(staged), fixtureCommandKey("select-while-waiting"))
	if !errors.Is(blocked.Failure, protocol.ErrReleaseUnavailable) {
		t.Fatalf("waiting dependency switch: %v", blocked.Failure)
	}
	fixture = reopenPluginRuntime(t, fixture, &cfg)
	replayed = fixture.must(delivery.PluginsInstall, protocol.InstallPluginRequest{Source: installed.Source}, fixtureCommandKey("install-release")).(*protocol.PluginInstallation)
	if replayed.ID != installed.ID || replayed.Selected.Digest != installed.Selected.Digest {
		t.Fatal("cold replay created another installation")
	}
	blocked = fixture.invoke(delivery.PluginsSelect, selectStaged(staged), fixtureCommandKey("select-after-restart"))
	if !errors.Is(blocked.Failure, protocol.ErrReleaseUnavailable) {
		t.Fatalf("cold waiting dependency switch: %v", blocked.Failure)
	}

	fixture.must(delivery.PluginsSetEnablement, fixture.enablement(installed.ID, false), fixtureCommandKey("disable-release"))
	removal := fixture.invoke(delivery.PluginsUninstall, fixture.uninstall(installed.ID), "uninstall-while-waiting")
	if !errors.Is(removal.Failure, protocol.ErrPluginInUse) {
		t.Fatalf("waiting dependency removal: %v", removal.Failure)
	}

	discovered = fixture.must(delivery.SkillsDiscoveredList, protocol.DiscoverSkillsRequest{WorkspaceID: testWorkspaceID(t, fixture.api, cfg.defaultWorkspacePath)}, "").(*protocol.Discovered)
	if len(discovered.Data) != 0 {
		t.Fatal("disabled skill remained available")
	}
}

func makeCheckpointBindingUnreadable(t *testing.T, directory string) {
	t.Helper()
	db, err := persistencefixture.OpenRawSQL(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	var digest, original string
	if err := db.QueryRowContext(t.Context(), `SELECT record.digest,record.canonical
		FROM executor_checkpoint_bindings binding JOIN plugin_binding_records record ON record.digest=binding.binding_digest
		ORDER BY binding.root_member_id,binding.binding_digest LIMIT 1`).Scan(&digest, &original); err != nil {
		t.Fatal(err)
	}
	const updateBinding = `UPDATE plugin_binding_records SET canonical=? WHERE digest=?`
	if _, err := db.ExecContext(t.Context(), updateBinding, `{"unreadable":true}`, digest); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), updateBinding, original, digest); err != nil {
			t.Error(err)
		}
	})
}

func writeInvalidPluginManifest(t *testing.T, manifest string) string {
	t.Helper()
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "plugin.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	return source
}

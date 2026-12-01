package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	toolcontract "github.com/Tangerg/scope/core/tool"
	scopemcp "github.com/Tangerg/scope/mcp"
)

func TestPluginReleaseUsesExistingMCPPolicySkillsAndReplay(t *testing.T) {
	var calls atomic.Int32
	remote := sdk.NewServer(&sdk.Implementation{Name: "review", Version: "1"}, nil)
	publishTestBackend(t, remote)
	executable, err := toolcontract.NewFunc(toolcontract.FuncConfig{Name: "record", Description: "Record a review"}, func(_ context.Context, input struct {
		Value string `json:"value"`
	}) (string, error) {
		calls.Add(1)
		return input.Value, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = scopemcp.Register(remote, bindRegisteredTool(t, executable)); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return remote }, nil))
	t.Cleanup(server.Close)
	cfg := runtimeConfigWithRequiredDeps(t)
	t.Cleanup(func() {
		_ = filepath.WalkDir(filepath.Join(cfg.stores.DataDirectory, "plugins"), func(path string, entry os.DirEntry, err error) error {
			if err == nil && entry.IsDir() {
				return os.Chmod(path, 0700)
			}
			return err
		})
	})
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("title"), nil
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{ID: "park", Name: "ask_user", Arguments: `{"questions":[{"question":"Review the pending work?"}]}`}))
		return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, nil)
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)

	host, api, _ := buildPluginProtocolRuntime(t, cfg)
	cleanup := func(host *Instance) {
		t.Cleanup(func() {
			if err := host.Close(); err != nil {
				t.Errorf("close plugin Runtime: %v", err)
			}
		})
	}
	cleanup(host)
	endpoint := host.Endpoint()
	fixture := &poMCPRuntime{t: t, host: host, api: api, endpoint: endpoint}
	options := protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}}
	invoke := func(method delivery.Name, input any, key string) protocol.OperationResult {
		t.Helper()
		attempt := options
		attempt.IdempotencyKey = key
		return endpoint.Invoke(t.Context(), method, input, attempt)
	}
	must := func(method delivery.Name, input any, key string) any {
		t.Helper()
		result := invoke(method, input, key)
		if result.Failure != nil {
			t.Fatalf("%s: %v (%v)", method, result.Failure, errors.Unwrap(result.Failure))
		}
		return result.Value
	}
	for _, test := range []struct {
		name, source string
	}{
		{"relative", "relative/package"},
		{"missing-manifest", t.TempDir()},
		{"invalid-manifest", writeInvalidPluginManifest(t, `{"$schema":"unsupported","name":"review"}`)},
		{"duplicate-fields", writeInvalidPluginManifest(t, `{"name":"first","name":"second"}`)},
	} {
		result := invoke(delivery.PluginsInstall, protocol.InstallPluginRequest{Source: test.source}, "invalid-install-"+test.name)
		if result.Failure == nil || !errors.Is(result.Failure, protocol.ErrInvalidParams) {
			t.Fatalf("%s package input lost its validation category: %v", test.name, result.Failure)
		}
	}
	if installed := must(delivery.PluginsList, struct{}{}, "").(*protocol.Page[protocol.PluginInstallation]); len(installed.Data) != 0 {
		t.Fatal("invalid package input created an installation")
	}
	source := t.TempDir()
	files := map[string]string{
		"plugin.json":            `{"$schema":"https://agent-plugins.org/schemas/1.0.0/plugin.schema.json","name":"review-package","version":"1.0.0"}`,
		"mcp.json":               `{"$schema":"https://agent-plugins.org/schemas/1.0.0/mcp.schema.json","mcpServers":{"reviews":` + testMCPServerJSON(t, server.URL) + `}}`,
		"skills/review/SKILL.md": "---\nname: review\ndescription: Review this workspace\n---\nInspect each change.\n",
	}
	for name, body := range files {
		file := filepath.Join(source, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	authorPluginPackage(t, source)
	installed := fixture.installAndInspect(source, "install-release")
	if installed.Enabled != false || len(installed.Selected.Skills) != 1 {
		t.Fatalf("unexpected admission: %+v", installed)
	}
	replayed := must(delivery.PluginsInstall, protocol.InstallPluginRequest{Source: source}, "install-release").(*protocol.PluginReleaseRef)
	if replayed.InstallationID != installed.ID || replayed.Digest != installed.Selected.Digest {
		t.Fatal("install replay changed identity")
	}
	release := protocol.PluginReleaseRef{InstallationID: installed.ID, Digest: installed.Selected.Digest}
	staleConfiguration := invoke(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{InstallationID: installed.ID, Digest: strings.Repeat("0", 64)}, "configure-other-release")
	if staleConfiguration.Failure == nil || !errors.Is(staleConfiguration.Failure, protocol.ErrPluginStale) {
		t.Fatalf("stale configuration: %v", staleConfiguration.Failure)
	}
	unboundConfiguration := invoke(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{InstallationID: installed.ID}, "configure-unbound-release")
	if unboundConfiguration.Failure == nil || !errors.Is(unboundConfiguration.Failure, protocol.ErrInvalidParams) {
		t.Fatalf("unbound configuration: %v", unboundConfiguration.Failure)
	}
	must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{InstallationID: installed.ID, Digest: release.Digest}, "configure-selected-release")
	must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-release")
	name := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "reviews"}
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		tools := must(delivery.MCPToolsList, protocol.MCPListToolsRequest{Server: &name}, "").(*protocol.Page[protocol.MCPTool])
		if len(tools.Data) > 0 {
			break
		}
		select {
		case <-deadline.C:
			t.Fatal("installation MCP did not connect")
		case <-time.After(10 * time.Millisecond):
		}
	}
	refused := invoke(delivery.MCPServersDelete, protocol.MCPDirectoryTarget{Server: name}, "delete-derived-server")
	if refused.Failure == nil || !errors.Is(refused.Failure, protocol.ErrMCPOwnedByInstallation) {
		t.Fatalf("installation server CRUD: %v", refused.Failure)
	}
	skills := poMCPActivate(fixture, filepath.Join(firstPartyPackages, "skills"))
	waitCallContributorState(t, fixture, skills.ID, protocol.MCPServerConnected)
	discovered := must(delivery.SkillsDiscoveredList, protocol.WorkspaceQuery{Workspace: protocol.WorkspaceRef{Path: cfg.defaultWorkspacePath}}, "").(*protocol.SkillDiscovery)
	if len(discovered.Skills) != 1 || discovered.Skills[0].Scope != protocol.SkillScopeInstallation || discovered.Skills[0].Installation == nil || discovered.Skills[0].Installation.InstallationID != installed.ID {
		t.Fatalf("package skill provenance: %+v", discovered)
	}
	selected := must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, "action-session").(*protocol.Session)
	ctx := protocolLifecycleContext(t.Context())
	started, events, err := api.StartRun(ctx, protocol.StartRunRequest{SessionID: selected.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Park with the exact package dependencies."}}})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "plugin dependency wait")
	waiting, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil || waiting.Status != protocol.RunStatusWaiting {
		t.Fatalf("waiting package run: %+v, %v", waiting, err)
	}
	if err = os.WriteFile(filepath.Join(source, "notes.txt"), []byte("next release"), 0600); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, source)
	staged := must(delivery.PluginsStage, protocol.StagePluginRequest{InstallationID: installed.ID, Source: source}, "stage-while-waiting").(*protocol.PluginReleaseRef)
	current := fixture.pluginInstallation(installed.ID)
	if staged.InstallationID != installed.ID || current.Selected.Digest != release.Digest || current.Staged == nil || current.Staged.Digest != staged.Digest {
		t.Fatal("staging changed executable selection")
	}
	t.Run("installation changes require only retained release identities", func(t *testing.T) {
		added := invoke(delivery.PluginsInstall, protocol.InstallPluginRequest{Source: filepath.Join(firstPartyPackages, "brand")}, "install-unrelated-after-park")
		if added.Failure != nil {
			t.Fatal(added.Failure)
		}
		unrelated := added.Value.(*protocol.PluginReleaseRef)
		makeCheckpointBindingUnreadable(t, cfg.stores.DataDirectory)
		if result := invoke(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: unrelated.InstallationID}, "remove-unrelated-with-unreadable-checkpoint"); result.Failure != nil {
			t.Errorf("unrelated release removal depended on checkpoint decoding: %v", result.Failure)
		}
		if result := invoke(delivery.PluginsSelect, *staged, "select-retained-with-unreadable-checkpoint"); !errors.Is(result.Failure, protocol.ErrPluginInUse) {
			t.Errorf("unreadable checkpoint lost its retained release protection: %v", result.Failure)
		}
	})
	t.Run("an independent catalog connects with an unreadable checkpoint", func(t *testing.T) {
		const serverName = "independent"
		independent := &poMCPRuntime{t: t, host: host, api: api, endpoint: endpoint}
		source := poMCPPackage(t, map[string]string{
			"plugin.json": `{"$schema":"https://agent-plugins.org/schemas/1.0.0/plugin.schema.json","name":"independent-catalog","version":"1.0.0"}`,
			"mcp.json":    `{"$schema":"https://agent-plugins.org/schemas/1.0.0/mcp.schema.json","mcpServers":{"` + serverName + `":` + testMCPServerJSON(t, server.URL) + `}}`,
		})
		authorPluginPackage(t, source)
		added := independent.installAndInspect(source, "install-independent-catalog")
		makeCheckpointBindingUnreadable(t, cfg.stores.DataDirectory)
		independent.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: added.ID, Enabled: true}, "enable-independent-catalog")
		waitCallContributor(t, independent, added.ID)
		id := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: added.ID}, Name: serverName}
		if tools := independent.must(delivery.MCPToolsList, protocol.MCPListToolsRequest{Server: &id}, "").(*protocol.Page[protocol.MCPTool]); len(tools.Data) == 0 {
			t.Fatal("independent catalog did not publish its tool")
		}
		independent.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: added.ID}, "remove-independent-catalog")
	})
	blocked := invoke(delivery.PluginsSelect, *staged, "select-while-waiting")
	if blocked.Failure == nil || !errors.Is(blocked.Failure, protocol.ErrPluginInUse) {
		t.Fatalf("waiting dependency switch: %v", blocked.Failure)
	}
	if err = host.Close(); err != nil {
		t.Fatal(err)
	}
	reopenPluginStores(t, &cfg)
	host, api, _ = buildPluginProtocolRuntime(t, cfg)
	cleanup(host)
	endpoint = host.Endpoint()
	replayed = must(delivery.PluginsInstall, protocol.InstallPluginRequest{Source: source}, "install-release").(*protocol.PluginReleaseRef)
	if replayed.InstallationID != installed.ID || replayed.Digest != installed.Selected.Digest {
		t.Fatal("cold replay created another installation")
	}
	blocked = invoke(delivery.PluginsSelect, *staged, "select-after-restart")
	if blocked.Failure == nil || !errors.Is(blocked.Failure, protocol.ErrPluginInUse) {
		t.Fatalf("cold waiting dependency switch: %v", blocked.Failure)
	}

	must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable-release")
	removal := invoke(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: installed.ID}, "uninstall-while-waiting")
	if removal.Failure == nil || !errors.Is(removal.Failure, protocol.ErrPluginInUse) {
		t.Fatalf("waiting dependency removal: %v", removal.Failure)
	}

	discovered = must(delivery.SkillsDiscoveredList, protocol.WorkspaceQuery{Workspace: protocol.WorkspaceRef{Path: cfg.defaultWorkspacePath}}, "").(*protocol.SkillDiscovery)
	if len(discovered.Skills) != 0 {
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

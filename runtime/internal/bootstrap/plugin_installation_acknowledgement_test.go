package bootstrap

import (
	"errors"
	"slices"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestPluginInstallCommitsWithItsOriginalAcknowledgement(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	source, digest := releaseChoiceSource(t, "installation receipt")
	request := protocol.InstallPluginRequest{Source: source}
	const key = "install-original-release"

	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	failed := r.Endpoint().Invoke(t.Context(), delivery.PluginsInstall, request, protocol.CallMetadata{
		IdempotencyKey: key, RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)},
	})
	allowReceipt()
	if failed.Failure == nil {
		t.Fatal("installation succeeded with a refused receipt")
	}
	if _, err := cfg.stores.PluginReleases.Get(t.Context(), digest); !errors.Is(err, plugin.ErrNotFound) {
		t.Fatalf("refused install left release %s in the catalog: %v", digest, err)
	}

	r = reopenPluginRuntime(t, r, &cfg)
	if page := r.must(delivery.PluginsList, struct{}{}, "").(*protocol.List[protocol.PluginInstallation]); len(page.Data) != 0 {
		t.Fatalf("%d installations escaped the acknowledgement transaction", len(page.Data))
	}
	first := r.must(delivery.PluginsInstall, request, key).(*protocol.PluginReleaseRef)
	r.must(delivery.PluginsUninstall, protocol.PluginRequest{InstallationID: first.InstallationID}, "uninstall-acknowledged-installation")
	if release, err := cfg.stores.PluginReleases.Get(t.Context(), digest); err != nil || release.Digest() != digest {
		t.Fatalf("uninstall lost the original acknowledged release %s: %v", digest, err)
	}
	replayed := r.must(delivery.PluginsInstall, request, key).(*protocol.PluginReleaseRef)
	if *replayed != *first {
		t.Fatal("install replay changed the original release identity")
	}
	if page := r.must(delivery.PluginsList, struct{}{}, "").(*protocol.List[protocol.PluginInstallation]); len(page.Data) != 0 {
		t.Fatal("install replay restored the removed installation")
	}
}

func TestPluginConfigurationCommitsWithItsOriginalAcknowledgement(t *testing.T) {
	cfg := testRuntimeConfig(t)
	const server = "reviews"
	source := poMCPPackage(t, echoPackage(t, echoBackend(t, server, "record")))
	authorPluginPackage(t, source)
	r := poMCPOpen(t, cfg)
	installed := r.installAndInspect(source, "install-for-configuration")
	disable := protocol.ConfigurePluginRequest{
		InstallationID: installed.ID, Digest: installed.Selected.Digest,
		ServerChanges: map[string]protocol.PluginComponentChange{server: protocol.PluginComponentDisable},
	}
	const key = "configure-original-disable"
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	failed := r.Endpoint().Invoke(t.Context(), delivery.PluginsConfigure, disable, protocol.CallMetadata{
		IdempotencyKey: key, RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)},
	})
	allowReceipt()
	if failed.Failure == nil {
		t.Fatal("configuration succeeded with a refused receipt")
	}

	r = reopenPluginRuntime(t, r, &cfg)
	requireDisabled := func(want bool) {
		t.Helper()
		if current := r.pluginInstallation(installed.ID); slices.Contains(current.DisabledServers, server) != want {
			t.Fatalf("disabled server state = %v, want %t", current.DisabledServers, want)
		}
	}
	requireDisabled(false)
	r.must(delivery.PluginsConfigure, disable, key)
	requireDisabled(true)
	enable := protocol.ConfigurePluginRequest{
		InstallationID: installed.ID, Digest: installed.Selected.Digest,
		ServerChanges: map[string]protocol.PluginComponentChange{server: protocol.PluginComponentEnable},
	}
	r.must(delivery.PluginsConfigure, enable, "configure-later-enable")
	r.must(delivery.PluginsConfigure, disable, key)
	requireDisabled(false)

	const unchanged = "confirm-current-server-configuration"
	r.must(delivery.PluginsConfigure, enable, unchanged)
	r.must(delivery.PluginsConfigure, disable, "configure-later-disable")
	r.must(delivery.PluginsConfigure, enable, unchanged)
	requireDisabled(true)
}

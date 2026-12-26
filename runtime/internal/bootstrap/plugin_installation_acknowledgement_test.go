package bootstrap

import (
	"errors"
	"reflect"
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
	request := protocol.InstallPluginRequest{Source: r.packageSource(source)}
	const key = "install-original-release"

	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	failed := r.Endpoint().Invoke(t.Context(), delivery.PluginsInstall, request, protocol.CommandOptions{
		IdempotencyKey: key})
	allowReceipt()
	if failed.Failure == nil {
		t.Fatal("installation succeeded with a refused receipt")
	}
	if _, err := cfg.stores.PluginReleases.Get(t.Context(), digest); !errors.Is(err, plugin.ErrNotFound) {
		t.Fatalf("refused install left release %s in the catalog: %v", digest, err)
	}

	r = reopenPluginRuntime(t, r, &cfg)
	if page := r.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "").(*protocol.Page[protocol.PluginInstallation]); len(page.Data) != 0 {
		t.Fatalf("%d installations escaped the acknowledgement transaction", len(page.Data))
	}
	first := r.must(delivery.PluginsInstall, request, key).(*protocol.PluginInstallation)
	r.must(delivery.PluginsUninstall, r.retiredInstallation(first.ID), "uninstall-acknowledged-installation")
	if release, err := cfg.stores.PluginReleases.Get(t.Context(), digest); err != nil || release.Digest() != digest {
		t.Fatalf("uninstall lost the original acknowledged release %s: %v", digest, err)
	}
	replayed := r.must(delivery.PluginsInstall, request, key).(*protocol.PluginInstallation)
	if !reflect.DeepEqual(replayed, first) {
		t.Fatal("install replay changed the original release identity")
	}
	if page := r.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "").(*protocol.Page[protocol.PluginInstallation]); len(page.Data) != 0 {
		t.Fatal("install replay restored the removed installation")
	}
}

func TestPluginConfigurationCommitsWithItsOriginalAcknowledgement(t *testing.T) {
	cfg := testRuntimeConfig(t)
	const skill = "review"
	files := testPackage(t, "review-package", nil)
	files["skills/"+skill+"/SKILL.md"] = "---\nname: " + skill + "\ndescription: Review this workspace\n---\nInspect each change.\n"
	source := poMCPPackage(t, files)
	authorPluginPackage(t, source)
	r := poMCPOpen(t, cfg)
	installed := r.installAndInspect(source, "install-for-configuration")
	disable := protocol.ConfigurePluginRequest{
		ReleaseID: protocol.ReleaseID{InstallationID: installed.ID, Release: installed.Selected.Digest}, Version: r.installation(installed.ID).Version,
		Skills: map[string]bool{skill: false},
	}
	const key = "configure-original-disable"
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	failed := r.Endpoint().Invoke(t.Context(), delivery.PluginsConfigure, disable, protocol.CommandOptions{
		IdempotencyKey: key})
	allowReceipt()
	if failed.Failure == nil {
		t.Fatal("configuration succeeded with a refused receipt")
	}

	r = reopenPluginRuntime(t, r, &cfg)
	requireDisabled := func(want bool) {
		t.Helper()
		if current := r.pluginInstallation(installed.ID); slices.Contains(current.DisabledSkills, skill) != want {
			t.Fatalf("disabled skills = %v, want %t", current.DisabledSkills, want)
		}
	}
	requireDisabled(false)
	r.must(delivery.PluginsConfigure, disable, key)
	requireDisabled(true)
	enable := protocol.ConfigurePluginRequest{
		ReleaseID: protocol.ReleaseID{InstallationID: installed.ID, Release: installed.Selected.Digest}, Version: r.installation(installed.ID).Version,
		Skills: map[string]bool{skill: true},
	}
	r.must(delivery.PluginsConfigure, enable, "configure-later-enable")
	r.must(delivery.PluginsConfigure, disable, key)
	requireDisabled(false)

	const unchanged = "confirm-current-skill-configuration"
	enable.Version = r.installation(installed.ID).Version
	r.must(delivery.PluginsConfigure, enable, unchanged)
	disable.Version = r.installation(installed.ID).Version
	r.must(delivery.PluginsConfigure, disable, "configure-later-disable")
	r.must(delivery.PluginsConfigure, enable, unchanged)
	requireDisabled(true)
}

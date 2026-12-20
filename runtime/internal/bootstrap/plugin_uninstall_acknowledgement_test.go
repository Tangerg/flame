package bootstrap

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestPluginUninstallCommitsWithItsOriginalAcknowledgement(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	source := filepath.Join(firstPartyPackages, "guardrails")
	installed := poMCPActivate(r, source)
	server := installedServerKey(installed.ID, "guardrails")
	r.must(delivery.MCPServersReconnect, r.serverTarget(server), "activate-before-uninstall")
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	r.mustFail(delivery.PluginsUninstall, r.uninstall(installed.ID), fixtureCommandKey("remove-active"), protocol.ErrPluginInUse)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), "withdraw-before-uninstall")
	request := r.retiredInstallation(installed.ID)
	const key = "uninstall-original-installation"

	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	failed := r.Endpoint().Invoke(t.Context(), delivery.PluginsUninstall, request, protocol.CommandOptions{
		IdempotencyKey: key})
	allowReceipt()
	if failed.Failure == nil {
		t.Fatal("uninstall succeeded with a refused receipt")
	}

	r = reopenPluginRuntime(t, r, &cfg)
	if previous := r.pluginInstallation(installed.ID); previous.Enabled || previous.Version != request.Version || previous.Selected.Digest != installed.Selected.Digest {
		t.Fatal("a refused uninstall changed the original installation")
	}
	r.must(delivery.PluginsUninstall, request, key)
	page := r.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "").(*protocol.Page[protocol.PluginInstallation])
	if len(page.Data) != 0 {
		t.Fatal("an acknowledged uninstall left the original installation")
	}
	missing := r.Endpoint().Invoke(t.Context(), delivery.PluginsUninstall, request, protocol.CommandOptions{
		IdempotencyKey: "uninstall-absent-installation"})
	if !errors.Is(missing.Failure, protocol.ErrNotFound) {
		t.Fatalf("uninstalling an absent installation returned %v", missing.Failure)
	}

	replacement := r.installAndInspect(source, "install-after-uninstall")
	if replacement.ID == installed.ID {
		t.Fatal("a new installation reused the removed installation's identity")
	}
	r.must(delivery.PluginsUninstall, request, key)
	if current := r.pluginInstallation(replacement.ID); current.Selected.Digest != installed.Selected.Digest {
		t.Fatal("the repeated uninstall changed the replacement installation")
	}
}

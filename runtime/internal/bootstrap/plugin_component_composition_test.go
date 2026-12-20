package bootstrap

import (
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func TestIndependentComponentPackagesComposeThroughInstallationLifecycle(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	install := func(name string) (*installedFixture, string) {
		t.Helper()
		source := t.TempDir()
		if err := copyProjectPackage(t.Context(), filepath.Join("../../../examples/plugins/composition", name), source); err != nil {
			t.Fatal(err)
		}
		authorPluginPackage(t, source)
		row := r.installAndInspect(source, fixtureCommandKey("install-"+name))
		if len(row.Details.Diagnostics) != 0 || len(row.Details.Servers) != 0 {
			t.Fatalf("independent component admission: %+v", row.Selected)
		}
		r.must(delivery.PluginsSetEnablement, r.enablement(row.ID, true), fixtureCommandKey("enable-"+name))
		return r.pluginInstallation(row.ID), source
	}
	request := func(owner *installedFixture, point string, order ...protocol.Source) protocol.ResolvePluginPointRequest {
		return protocol.ResolvePluginPointRequest{Owner: selectedRelease(owner.PluginInstallation), PointID: point, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: owner.ID}, Attributes: []byte(`{}`), Order: order}
	}
	resolve := func(owner *installedFixture, point string, want int) *protocol.PointResult {
		t.Helper()
		rows := r.must(delivery.BindingsPoint, request(owner, point), "").(*protocol.PointResult)
		if len(rows.Matches) != want {
			t.Fatalf("%s/%s has %d contributions, want %d", owner.Selected.Name, point, len(rows.Matches), want)
		}
		return rows
	}
	consumer, _ := install("consumer")
	resolve(consumer, "panels", 0)
	provider, source := install("provider")
	panels := resolve(consumer, "panels", 1)
	if panels.Matches[0].Source.InstallationID != provider.ID || panels.Matches[0].Source.Release != provider.Selected.Digest {
		t.Fatal("point lost the original component provider")
	}
	if resolve(provider, "details", 1).Matches[0].Source.InstallationID != consumer.ID {
		t.Fatal("reverse contribution was not independently installed")
	}
	candidates := resolve(consumer, "frames", 2)
	inner, outer := candidates.Matches[0].Source, candidates.Matches[1].Source
	if inner != provider.pointSource("inner") || outer != provider.pointSource("outer") {
		t.Fatal("decoration discovery lost the canonical source order")
	}
	r.mustFail(delivery.BindingsPoint, request(consumer, "frames", outer), "", protocol.ErrContractInvalid)
	r.mustFail(delivery.BindingsPoint, request(consumer, "frames", inner, inner), "", protocol.ErrContractInvalid)
	frames := request(consumer, "frames", outer, inner)
	ordered := r.must(delivery.BindingsPoint, frames, "").(*protocol.PointResult)
	if len(ordered.Matches) != 2 || ordered.Matches[0].ID != "outer" || ordered.Matches[1].ID != "inner" {
		t.Fatal("consumer's decoration order was not preserved")
	}
	choices := resolve(consumer, "summary", 2)
	summary := request(consumer, "summary", choices.Matches[1].Source)
	selectedSummary := r.must(delivery.BindingsPoint, summary, "").(*protocol.PointResult)
	if len(selectedSummary.Matches) != 1 || selectedSummary.Matches[0].Source != provider.pointSource("summary") {
		t.Fatal("point did not select the requested source")
	}
	r.mustFail(delivery.BindingsPoint, request(consumer, "summary", choices.Matches[0].Source, choices.Matches[1].Source), "", protocol.ErrContractInvalid)
	empty := request(consumer, "summary", []protocol.Source{}...)
	if len(r.must(delivery.BindingsPoint, empty, "").(*protocol.PointResult).Matches) != 0 {
		t.Fatal("an explicit empty selection returned a provider")
	}
	resource := protocol.PluginAssetRequest{ReleaseID: selectedRelease(provider.PluginInstallation), ComponentID: "panel", Path: "io.github.tangerg.flame/components/component.js"}
	r.requireComponentModule(resource)
	unknown := resource
	unknown.ComponentID = "missing"
	r.mustFail(delivery.PluginsAsset, unknown, "", protocol.ErrAssetForbidden)
	r.must(delivery.PluginsSetEnablement, r.enablement(provider.ID, false), fixtureCommandKey("disable-provider"))
	resolve(consumer, "panels", 0)
	r.mustFail(delivery.BindingsPoint, summary, "", protocol.ErrSourceChanged)
	r.mustFail(delivery.PluginsAsset, resource, "", protocol.ErrAssetForbidden)
	r.must(delivery.PluginsSetEnablement, r.enablement(provider.ID, true), fixtureCommandKey("reenable-provider"))
	resolve(consumer, "panels", 1)
	staged := stageCommandReplacement(t, r, provider, source)
	if resolve(consumer, "panels", 1).Matches[0].Source.Release != provider.Selected.Digest {
		t.Fatal("staging advanced selected membership")
	}
	selected := r.must(delivery.PluginsSelect, selectStaged(staged.PluginInstallation), fixtureCommandKey("select-provider")).(*protocol.PluginInstallation)
	if resolve(consumer, "panels", 1).Matches[0].Source.Release != selected.Selected.Digest {
		t.Fatal("selected upgrade did not replace the binding")
	}
	r.mustFail(delivery.PluginsAsset, resource, "", protocol.ErrAssetForbidden)
	r.mustFail(delivery.BindingsPoint, summary, "", protocol.ErrSourceChanged)
	resource.Release = selected.Selected.Digest
	r.requireComponentModule(resource)
	r.must(delivery.PluginsSetEnablement, r.enablement(consumer.ID, false), fixtureCommandKey("disable-consumer"))
	r.mustFail(delivery.BindingsPoint, request(consumer, "panels"), "", protocol.ErrSourceChanged)
	provider = r.pluginInstallation(provider.ID)
	resolve(provider, "details", 0)
	r.must(delivery.PluginsSetEnablement, r.enablement(consumer.ID, true), fixtureCommandKey("reenable-consumer"))
	resolve(provider, "details", 1)
	r.must(delivery.PluginsSetEnablement, r.enablement(provider.ID, false), fixtureCommandKey("stop-after-release"))
	r.must(delivery.PluginsUninstall, r.retiredInstallation(provider.ID), fixtureCommandKey("uninstall-provider"))
	resolve(consumer, "panels", 0)
	r.mustFail(delivery.PluginsAsset, resource, "", protocol.ErrAssetForbidden)
}

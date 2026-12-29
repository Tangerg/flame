package bootstrap

import (
	"bytes"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func distributionRuntime(t *testing.T, preset string) assemblyConfig {
	t.Helper()
	cfg := testRuntimeConfig(t)
	cfg.initializeDistribution = true
	supplyDistribution(t, &cfg, preset)
	return cfg
}

// supplyDistribution replaces the distribution as an update of Flame does.
func supplyDistribution(t *testing.T, cfg *assemblyConfig, preset string) {
	t.Helper()
	cfg.deployment = testsupport.Must(localruntime.DistributionAt(t.TempDir()))
	root := cfg.deployment.PluginDirectory()
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, distributionPresetFile), []byte(preset), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.distribution = testsupport.Must(readDistributionPreset(root))
	for name := range cfg.distribution.Packages {
		if err := os.CopyFS(filepath.Join(root, name), os.DirFS(filepath.Join(firstPartyPackages, name))); err != nil {
			t.Fatal(err)
		}
	}
}

func listedInstallations(r *poMCPRuntime) map[string]protocol.PluginInstallation {
	r.t.Helper()
	page := r.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "").(*protocol.Page[protocol.PluginInstallation])
	result := make(map[string]protocol.PluginInstallation)
	for _, row := range page.Data {
		if _, duplicate := result[row.Selected.Name]; duplicate {
			r.t.Fatalf("duplicate installation %q", row.Selected.Name)
		}
		result[row.Selected.Name] = row
	}
	return result
}

func TestDistributionRebuildPreservesChoicesAndCapturesNewExecutions(t *testing.T) {
	cfg := distributionRuntime(t, `{
        "packages":{"schedules":true,"guardrails":true,"feedback":true,"brand":false,"locale-zh":true},
        "providers":[{"package":"flame.schedules","contribution":"schedules-provider"},{"package":"flame.feedback","contribution":"feedback"}],
        "workspaceTools":"read-only"
    }`)
	r := poMCPOpen(t, cfg)
	first := listedInstallations(r)
	schedules := first["flame.schedules"]
	r.awaitTool(schedules.ID, "schedules_list")
	original := r.role("schedules")
	if original.Choice == nil || original.Resolved == nil || original.Resolved.Release != schedules.Selected.Digest {
		t.Fatalf("missing initial choice: %+v", original)
	}
	input := testsupport.SchedulesCreateV2Input{Title: "Kept across distributions", Instructions: "Inspect progress.", Cron: "0 0 1 1 *", TimeZone: "UTC", Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "hostPath", Path: &cfg.defaultWorkspacePath}}
	request := scheduleCreateRequest(r, input)
	key := fixtureCommandKey("create-before-upgrade")
	r.must(delivery.PluginsCall, request, key)
	guard := r.pluginInstallation(first["flame.guardrails"].ID)
	ref := testsupport.Must(pluginsdk.ModelInputContract()).Config().Reference
	compose := r.compose(ref, guard.source("guardrails-input"))
	composed := r.must(delivery.BindingsCompose, compose, fixtureCommandKey("compose-before-upgrade")).(*protocol.Composition)
	feedback := r.role(pluginsdk.FeedbackReference)
	r.must(delivery.BindingsChoose, protocol.ChooseRoleRequest{Role: feedback.Role, Version: feedback.Version}, fixtureCommandKey("clear-feedback"))
	r.must(delivery.PluginsSetEnablement, r.enablement(first["flame.feedback"].ID, false), fixtureCommandKey("disable-feedback"))
	r.must(delivery.PluginsUninstall, r.retiredInstallation(first["flame.brand"].ID), fixtureCommandKey("remove-brand"))
	locale := first["flame.locale.zh"]
	pin := protocol.SetPluginManagementRequest{ReleaseID: selectedRelease(&locale), Version: locale.Version, Management: protocol.PluginManual}
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	rejected := r.invoke(delivery.PluginsSetManagement, pin, fixtureCommandKey("pin-locale"))
	allowReceipt()
	if rejected.Failure == nil || r.installation(locale.ID).Version != locale.Version {
		t.Fatal("pin escaped the refused command transaction")
	}
	pinned := r.must(delivery.PluginsSetManagement, pin, fixtureCommandKey("pin-locale")).(*protocol.PluginInstallation)
	r.close()

	for name := range cfg.distribution.Packages {
		rebuildPackage(t, filepath.Join(cfg.deployment.PluginDirectory(), name))
	}
	r = reopenPluginRuntime(t, r, &cfg)
	second := listedInstallations(r)
	if len(second) != 4 || second["flame.brand"].ID != "" {
		t.Fatal("distribution recreated an uninstalled package")
	}
	for name, current := range second {
		old := first[name]
		if current.ID != old.ID || current.DistributionDigest == "" || current.DistributionDigest == old.Selected.Digest {
			t.Fatalf("installation identity or new target lost for %s: %+v", name, current)
		}
		if name == locale.Selected.Name {
			if current.Management != protocol.PluginManual || current.Version != pinned.Version || current.Selected.Digest != locale.Selected.Digest {
				t.Fatalf("manual pin was overridden: %+v", current)
			}
			continue
		}
		if current.Management != protocol.PluginDistribution || current.Selected.Digest != current.DistributionDigest || current.Version == old.Version || current.Staged != nil {
			t.Fatalf("distribution did not replace the selected release for %s: %+v", name, current)
		}
	}
	if second["flame.feedback"].Enabled || r.role(feedback.Role).Choice != nil {
		t.Fatal("upgrade reapplied first-run defaults")
	}
	active := r.role("schedules")
	if active.Choice == nil || *active.Choice != *original.Choice || active.Resolved == nil || active.Resolved.Release != second["flame.schedules"].Selected.Digest || active.Version == original.Version {
		t.Fatalf("role did not resolve through the upgraded installation: %+v", active)
	}
	r.mustFail(delivery.BindingsChoose, protocol.ChooseRoleRequest{Role: "schedules", Version: original.Version, Selected: original.Resolved}, fixtureCommandKey("stale-editor"), protocol.ErrSourceChanged)
	current := r.composition(ref)
	if len(current.Members) != 1 || current.Members[0].Choice != composed.Members[0].Choice || current.Members[0].Resolved == nil || current.Members[0].Resolved.Release != second["flame.guardrails"].Selected.Digest {
		t.Fatalf("ordered binding was not preserved: %+v", current)
	}
	replayed := r.must(delivery.BindingsCompose, compose, fixtureCommandKey("compose-before-upgrade")).(*protocol.Composition)
	if replayed.Version != composed.Version || len(replayed.Members) != 1 || replayed.Members[0].Resolved == nil || *replayed.Members[0].Resolved != compose.Members[0] {
		t.Fatal("upgrade rewrote composition command history")
	}
	lookup := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: key}, "").(*protocol.CommandLookup)
	if lookup.Receipt == nil || !lookup.Receipt.MatchesPlugin(request.InvocationTarget) {
		t.Fatal("command receipt was reattributed to the new release")
	}
	r.awaitTool(schedules.ID, "schedules_list")
	r.mustFail(delivery.PluginsCall, request, fixtureCommandKey("stale-source"), protocol.ErrSourceChanged)
	page := readSchedulePage(r)
	if len(page.Rows) != 1 || page.Rows[0].Title != input.Title {
		t.Fatalf("installation data was lost or original command was resubmitted: %+v", page.Rows)
	}
	enrollment := protocol.SetPluginManagementRequest{ReleaseID: selectedRelease(pinned), Version: pinned.Version, Management: protocol.PluginDistribution}
	enrolled := r.must(delivery.PluginsSetManagement, enrollment, fixtureCommandKey("follow-locale")).(*protocol.PluginInstallation)
	if enrolled.Selected.Digest != pinned.Selected.Digest || enrolled.Management != protocol.PluginDistribution {
		t.Fatal("enrollment also selected a release")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	if item := r.installation(locale.ID); item.Selected.Digest != second[locale.Selected.Name].DistributionDigest {
		t.Fatal("enrollment did not take effect on restart")
	}
	if r.role("schedules").Version != active.Version || r.installation(schedules.ID).Version != second["flame.schedules"].Version || r.composition(ref).Version != current.Version {
		t.Fatal("unchanged restart advanced an installation or binding")
	}
}

// An update brings its new plugins to a home that exists already. They arrive as
// in a new home, and nothing that a person decided changes.
func TestAnUpdateBringsItsNewPluginsOnce(t *testing.T) {
	cfg := distributionRuntime(t, `{
        "packages":{"feedback":true,"brand":false},
        "providers":[{"package":"flame.feedback","contribution":"feedback"}],
        "workspaceTools":"read-only"
    }`)
	r := poMCPOpen(t, cfg)
	before := listedInstallations(r)
	feedback := r.role(pluginsdk.FeedbackReference)
	r.must(delivery.BindingsChoose, protocol.ChooseRoleRequest{Role: feedback.Role, Version: feedback.Version}, fixtureCommandKey("clear-feedback"))
	r.must(delivery.PluginsUninstall, r.retiredInstallation(before["flame.brand"].ID), fixtureCommandKey("remove-brand"))

	supplyDistribution(t, &cfg, `{
        "packages":{"feedback":true,"brand":false,"schedules":true,"guardrails":false},
        "providers":[{"package":"flame.feedback","contribution":"feedback"},{"package":"flame.schedules","contribution":"schedules-provider"}],
        "workspaceTools":"read-only"
    }`)
	r = reopenPluginRuntime(t, r, &cfg)
	updated := listedInstallations(r)
	schedules, guardrails := updated["flame.schedules"], updated["flame.guardrails"]
	if len(updated) != 3 || updated["flame.feedback"].ID != before["flame.feedback"].ID || !schedules.Enabled || guardrails.ID == "" || guardrails.Enabled {
		t.Fatalf("installations after the update: %+v", updated)
	}
	if role := r.role("schedules"); role.Resolved == nil || role.Resolved.Release != schedules.Selected.Digest {
		t.Fatalf("a new plugin did not get its role: %+v", role)
	}
	if role := r.role(feedback.Role); role.Choice != nil {
		t.Fatalf("the update chose a plugin for a role that was cleared: %+v", role)
	}

	r.must(delivery.PluginsUninstall, r.retiredInstallation(guardrails.ID), fixtureCommandKey("remove-guardrails"))
	r = reopenPluginRuntime(t, r, &cfg)
	if later := listedInstallations(r); len(later) != 2 || later["flame.guardrails"].ID != "" {
		t.Fatalf("a removed plugin came back: %+v", later)
	}
}

func TestDistributionKeepsTheValueOfARewordedSetting(t *testing.T) {
	cfg := distributionRuntime(t, `{"packages":{"web":false},"providers":[],"workspaceTools":"read-only"}`)
	r := poMCPOpen(t, cfg)
	const setting, hosts = "http-allowed-hosts", "docs.example.test"
	first := listedInstallations(r)["flame.web"]
	r.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{
		ReleaseID: selectedRelease(&first), Version: first.Version,
		Inputs: map[string]protocol.SecretEdit{setting: {Op: protocol.SecretSet, Value: new(hosts)}},
	}, "allow-documentation-host")
	r.close()

	source := filepath.Join(cfg.deployment.PluginDirectory(), "web")
	path := filepath.Join(source, testDeclarationPath)
	before := testsupport.Must(os.ReadFile(path))
	reworded := bytes.Replace(before, []byte("Hosts for direct requests"), []byte("Hosts to read without a search service"), 1)
	if bytes.Equal(before, reworded) {
		t.Fatal("the package does not declare the wording this test changes")
	}
	if err := os.WriteFile(path, reworded, 0o600); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, source)
	r = reopenPluginRuntime(t, r, &cfg)
	current := r.pluginInstallation(first.ID)
	if current.Selected.Digest == first.Selected.Digest || current.Selected.Digest != current.DistributionDigest {
		t.Fatalf("a reworded setting held back the new distribution: %+v", current.PluginInstallation)
	}
	if value := current.Inputs[setting].Value; value == nil || *value != hosts {
		t.Fatalf("a reworded setting lost its value: %+v", current.Inputs[setting])
	}
}

func TestDistributionRespectsStagedAndSelectedReleases(t *testing.T) {
	cfg := distributionRuntime(t, `{"packages":{"brand":true},"providers":[],"workspaceTools":"read-only"}`)
	source := filepath.Join(cfg.deployment.PluginDirectory(), "brand")
	r := poMCPOpen(t, cfg)
	brand := r.pluginInstallation(listedInstallations(r)["flame.brand"].ID)
	staged := stageCommandReplacement(t, r, brand, source)
	r.close()
	rebuildPackage(t, source)
	rebuildPackage(t, source)
	r = reopenPluginRuntime(t, r, &cfg)
	pending := r.installation(brand.ID)
	if pending.Version != staged.Version || pending.Staged == nil || pending.Staged.Digest != staged.Staged.Digest || pending.DistributionDigest == pending.Staged.Digest {
		t.Fatal("startup consumed or overwrote a staged candidate")
	}
	chosen := r.must(delivery.PluginsSelect, selectStaged(pending), fixtureCommandKey("select-user-archive")).(*protocol.PluginInstallation)
	if chosen.Management != protocol.PluginManual || chosen.DistributionDigest != "" {
		t.Fatal("explicitly selected archive still follows the distribution")
	}
	r.mustFail(delivery.PluginsSetManagement, protocol.SetPluginManagementRequest{ReleaseID: selectedRelease(chosen), Version: chosen.Version, Management: protocol.PluginDistribution}, fixtureCommandKey("claim-same-name"), protocol.ErrSourceUntrusted)
	r = reopenPluginRuntime(t, r, &cfg)
	if r.installation(brand.ID).Selected.Digest != chosen.Selected.Digest {
		t.Fatal("startup displaced an explicitly selected archive")
	}
}

func TestChangedContractRequiresSeparateReleaseAndBindingDecisions(t *testing.T) {
	cfg := distributionRuntime(t, `{"packages":{"guardrails":true},"providers":[],"workspaceTools":"read-only"}`)
	r := poMCPOpen(t, cfg)
	guard := listedInstallations(r)["flame.guardrails"]
	ref := testsupport.Must(pluginsdk.ModelInputContract()).Config().Reference
	original := r.pluginInstallation(guard.ID).source("guardrails-input")
	choice := r.must(delivery.BindingsCompose, r.compose(ref, original), fixtureCommandKey("choose-original-input")).(*protocol.Composition)
	r.close()

	dir := filepath.Join(cfg.deployment.PluginDirectory(), "guardrails")
	contract := filepath.Join(dir, "io.github.tangerg.flame", "contracts", "input.generated.json")
	descriptor := testsupport.Must(pluginsdk.ModelInputContract()).Descriptor()
	descriptor.Methods[0].Name += ".revised"
	changed := testsupport.Must(json.Marshal(descriptor))
	if err := os.WriteFile(contract, changed, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := authorPluginPackage(t, dir).String()
	r = reopenPluginRuntime(t, r, &cfg)
	retained := r.installation(guard.ID)
	if retained.DistributionDigest != digest || retained.Selected.Digest != guard.Selected.Digest || retained.Version != guard.Version {
		t.Fatalf("modified contract advanced without review: %s -> %s, target %s", guard.Selected.Digest, retained.Selected.Digest, retained.DistributionDigest)
	}
	staged := r.must(delivery.PluginsStage, r.stage(guard.ID, dir), fixtureCommandKey("stage-revised-input")).(*protocol.PluginInstallation)
	approved := r.must(delivery.PluginsSelect, selectStaged(staged), fixtureCommandKey("approve-release")).(*protocol.PluginInstallation)
	if approved.Selected.Digest != digest {
		t.Fatal("manual selection did not activate the reviewed release")
	}
	row := r.composition(ref)
	if len(row.Members) != 1 || row.Members[0].Choice != choice.Members[0].Choice || row.Members[0].Resolved != nil ||
		row.Members[0].Availability != protocol.BindingIncompatible || len(row.Candidates) != 1 {
		t.Fatalf("new contract silently inherited an earlier choice: %+v", row)
	}
	resolution := protocol.ResolveBindingsRequest{Kind: protocol.BindingComposition, Contract: &ref}
	if resolved := r.must(delivery.BindingsResolve, resolution, "").(*protocol.Resolved); resolved.Ready || len(resolved.Bindings) != 0 {
		t.Fatal("failed to withhold an incompatible composition")
	}
	r.must(delivery.BindingsCompose, r.compose(ref, row.Candidates[0]), fixtureCommandKey("approve-contract"))
	if resolved := r.must(delivery.BindingsResolve, resolution, "").(*protocol.Resolved); !resolved.Ready || len(resolved.Bindings) != 1 || resolved.Bindings[0] != row.Candidates[0] {
		t.Fatal("newly approved contract did not resolve")
	}
}

func TestDistributionDoesNotRedirectAnInstalledFileRenderer(t *testing.T) {
	cfg := distributionRuntime(t, `{"packages":{"file-renderers":true},"providers":[],"workspaceTools":"read-only"}`)
	r := poMCPOpen(t, cfg)
	original := listedInstallations(r)["flame.file-renderers"]
	r.close()
	dir := filepath.Join(cfg.deployment.PluginDirectory(), "file-renderers")
	path := filepath.Join(dir, testDeclarationPath)
	data := testsupport.Must(os.ReadFile(path))
	revised := bytes.Replace(data, []byte(`"md"`), []byte(`"log"`), 1)
	if bytes.Equal(data, revised) {
		t.Fatal("no Markdown renderer in the distribution")
	}
	if err := os.WriteFile(path, revised, 0o600); err != nil {
		t.Fatal(err)
	}
	target := authorPluginPackage(t, dir).String()
	r = reopenPluginRuntime(t, r, &cfg)
	current := r.installation(original.ID)
	if current.Selected.Digest != original.Selected.Digest || current.Version != original.Version || current.DistributionDigest != target || target == original.Selected.Digest {
		t.Fatal("a renderer cannot gain access to a new file type on automatic update")
	}
	staged := r.must(delivery.PluginsStage, protocol.StagePluginRequest{InstallationID: current.ID, Version: current.Version, Source: protocol.PackageSource{
		Kind: protocol.PackageCatalog, CatalogID: releasecatalog.Distribution, EntryID: current.Selected.Name, SHA256: target,
	}}, fixtureCommandKey("stage-reviewed-renderer")).(*protocol.PluginInstallation)
	accepted := r.must(delivery.PluginsSelect, selectStaged(staged), fixtureCommandKey("accept-reviewed-renderer")).(*protocol.PluginInstallation)
	if accepted.Selected.Digest != target || accepted.Management != protocol.PluginDistribution {
		t.Fatalf("accepting a reviewed distribution update ended automatic updates: %+v", accepted)
	}
}

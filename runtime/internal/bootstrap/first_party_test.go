package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/runtime/internal/testsupport/pluginhost"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestFirstPartyPreflightsCatalogAndQuarantinesOptionalReleaseDiagnostics(t *testing.T) {
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: disttest.TempDirectory(t), ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stores.Close(); err != nil {
			t.Error(err)
		}
	})
	lifetime := newRuntimeLifetime(context.Background(), nil)
	t.Cleanup(func() {
		if err := lifetime.awaitShutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
	definitions := pluginhost.New(t, stores)
	packages, err := buildPluginPackages(assemblyConfig{stores: stores, deployment: testsupport.CurrentDistribution(t)}, lifetime, func(invalidation.Notice) {})
	if err != nil {
		t.Fatal(err)
	}
	catalog := filepath.Join(disttest.TempDirectory(t), "catalog")
	if err := os.Mkdir(catalog, 0700); err != nil {
		t.Fatal(err)
	}
	initialize := func(directory string) error {
		preset, err := readDistributionPreset(directory)
		if err != nil {
			return err
		}
		bundle, err := readDistribution(t.Context(), directory, preset)
		if err != nil {
			return err
		}
		return bundle.Activate(t.Context(), definitions, stores.Installations, packages, stores.ProviderSelections, stores.PluginCompositions)
	}
	preset := filepath.Join(catalog, distributionPresetFile)
	if err := os.WriteFile(preset, []byte(`{"packages":{"brand":true,"zz-invalid":true},"providers":[],"workspaceTools":"read-only"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(catalog, "brand"), os.DirFS(filepath.Join(firstPartyPackages, "brand"))); err != nil {
		t.Fatal(err)
	}
	invalid := filepath.Join(catalog, "zz-invalid")
	if err := os.Mkdir(invalid, 0700); err != nil {
		t.Fatal(err)
	}
	if err := initialize(catalog); err == nil {
		t.Fatal("invalid distribution appeared initialized")
	}
	initialized, err := stores.Installations.Initialized(t.Context())
	if err != nil || initialized {
		t.Fatalf("partial catalog marked initialized: %t, %v", initialized, err)
	}
	original, err := stores.Installations.List(t.Context())
	if err != nil || len(original) != 0 {
		t.Fatalf("preflight published installations: %d, %v", len(original), err)
	}
	content, err := os.ReadDir(filepath.Join(stores.DataDirectory, "plugins", "frame"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range content {
		if _, err := framevalue.ParseDigest(entry.Name()); err == nil {
			t.Fatalf("preflight left unreferenced content %s", entry.Name())
		}
	}
	if err := os.Remove(invalid); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(preset, []byte(`{"packages":{"brand":true},"providers":[{"package":"flame.schedules","contribution":"schedules-provider"}],"workspaceTools":"read-only"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := initialize(catalog); err == nil {
		t.Fatal("a distribution provider outside the catalog was accepted")
	}
	if installed, err := stores.Installations.List(t.Context()); err != nil || len(installed) != 0 {
		t.Fatalf("invalid provider preset published installations: %d, %v", len(installed), err)
	}
	if err := os.WriteFile(preset, []byte(`{"packages":{"brand":true,"diagnostic-release":true},"providers":[],"workspaceTools":"read-only"}`), 0600); err != nil {
		t.Fatal(err)
	}
	optional := filepath.Join(catalog, "diagnostic-release")
	if err := os.Mkdir(optional, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(optional, "plugin.json"), []byte(`{"$schema":"https://agent-plugins.org/schemas/1.0.0/plugin.schema.json","name":"flame.diagnostic-fixture","version":"1.0.0","description":"fixture","unsupportedField":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, optional)
	if err := initialize(catalog); err != nil {
		t.Fatal(err)
	}
	sources, err := os.ReadDir(catalog)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := stores.Installations.List(t.Context())
	if err != nil || len(rows) != len(sources)-1 {
		t.Fatalf("resumed catalog installed %d of %d packages: %v", len(rows), len(sources)-1, err)
	}
	var found bool
	for _, item := range rows {
		if item.Selected.Declaration().Name == "flame.diagnostic-fixture" {
			found = true
			if item.Installation.Enabled() || len(item.Selected.Declaration().Diagnostics) == 0 {
				t.Fatalf("optional release not quarantined: %+v", item)
			}
		}
	}
	if !found {
		t.Fatal("optional installation not available for diagnosis")
	}
	if err := initialize(catalog); err != nil {
		t.Fatalf("unchanged distribution did not restart: %v", err)
	}
	if err := initialize(filepath.Join(catalog, "absent")); err != nil {
		t.Fatalf("missing distribution prevented use of installed releases: %v", err)
	}
}

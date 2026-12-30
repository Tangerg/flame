package bootstrap

import (
	"os"
	"path/filepath"
	"testing"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestDistributionIsInstalledOnlyAsAWhole(t *testing.T) {
	cfg := distributionRuntime(t, `{"packages":{"brand":true,"locale-ja":true,"locale-zh":true},"providers":[{"package":"flame.schedules","contribution":"schedules-provider"}],"workspaceTools":"read-only"}`)
	ctx := t.Context()
	refuse := func(problem string) {
		t.Helper()
		instance, err := assemble(ctx, cfg, newRuntimeLifetime(ctx, cfg.resources), buildToolEnvironment)
		if err == nil {
			t.Fatalf("accepted %s (close: %v)", problem, instance.Close())
		}
		received, err := cfg.stores.Installations.ReceivedPackages(ctx)
		if err != nil || len(received) != 0 {
			t.Fatalf("%s counts as received: %v, %v", problem, received, err)
		}
		installed, err := cfg.stores.Installations.List(ctx)
		if err != nil || len(installed) != 0 {
			t.Fatalf("%s published %d installations: %v", problem, len(installed), err)
		}
		content, err := os.ReadDir(filepath.Join(cfg.stores.DataDirectory, "plugins", "frame"))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range content {
			if _, err := framevalue.ParseDigest(entry.Name()); err == nil {
				t.Fatalf("%s left unreferenced content %s", problem, entry.Name())
			}
		}
		reopenTestStores(t, &cfg)
	}

	refuse("a provider outside the preset")
	supplyDistribution(t, &cfg, `{"packages":{"brand":true,"locale-ja":true,"locale-zh":true},"providers":[],"workspaceTools":"read-only"}`)
	source := filepath.Join(cfg.deployment.PluginDirectory(), "locale-zh")
	manifest := filepath.Join(source, "manifest.json")
	if err := os.Rename(manifest, manifest+".missing"); err != nil {
		t.Fatal(err)
	}
	refuse("a missing manifest")
	if err := os.Rename(manifest+".missing", manifest); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(source, "unexpected.txt")
	if err := os.WriteFile(extra, []byte("unlisted"), 0o600); err != nil {
		t.Fatal(err)
	}
	refuse("an undeclared release file")
	if err := os.Remove(extra); err != nil {
		t.Fatal(err)
	}

	check := func() {
		t.Helper()
		host := poMCPOpen(t, cfg)
		defer host.close()
		installed := listedInstallations(host)
		if len(installed) != 3 {
			t.Fatalf("got %d installed packages, want 3", len(installed))
		}
		for _, name := range []string{"flame.brand", "flame.locale.ja", "flame.locale.zh"} {
			if _, found := installed[name]; !found {
				t.Fatalf("missing %s", name)
			}
		}
	}
	check()
	reopenTestStores(t, &cfg)
	check()
	reopenTestStores(t, &cfg)
	cfg.deployment = testsupport.Must(localruntime.DistributionAt(t.TempDir()))
	cfg.distribution = testsupport.Must(readDistributionPreset(cfg.deployment.PluginDirectory()))
	check()
}

package bootstrap

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestDamagedReleaseIsWithheldUntilItsFilesReturn(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := r.installAndInspect(filepath.Join(firstPartyPackages, "locale-fr"), fixtureCommandKey("install-locale"))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("enable-locale"))
	readLocale := func() error {
		result := r.invoke(delivery.PluginsReadLocale, protocol.ReadPluginLocaleRequest{ReleaseID: selectedRelease(installed.PluginInstallation), Tag: "fr"}, "")
		if result.Failure != nil {
			return result.Failure
		}
		return nil
	}
	if err := readLocale(); err != nil {
		t.Fatalf("read an intact release: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	changes := r.Endpoint().Invoke(ctx, delivery.RuntimeWatch, protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicPlugins}}}, protocol.CommandOptions{})
	if changes.Failure != nil {
		t.Fatal(changes.Failure)
	}

	repair := damageReleaseFile(t, cfg.stores.DataDirectory, plugin.Namespace+"/messages.json")
	if err := readLocale(); !errors.Is(err, protocol.ErrReleaseUnavailable) {
		t.Fatalf("read a damaged release: %v", err)
	}
	for event, err := range changes.Events {
		if err != nil {
			t.Fatalf("the damaged release was not announced: %v", err)
		}
		if event.(protocol.CatalogEvent).Affects(protocol.TopicPlugins) {
			break
		}
	}
	damaged := r.installation(installed.ID)
	if damaged.Realization != protocol.PluginRealizationUnavailable || damaged.Presentation != protocol.PluginPresentationWithheld {
		t.Fatalf("listed a damaged release as %s and %s", damaged.Realization, damaged.Presentation)
	}

	repair()
	repaired := r.installation(installed.ID)
	if repaired.Realization != protocol.PluginRealizationAvailable || repaired.Presentation != protocol.PluginPresentationAdmitted {
		t.Fatalf("listed a repaired release as %s and %s", repaired.Realization, repaired.Presentation)
	}
	if err := readLocale(); err != nil {
		t.Fatalf("read a repaired release: %v", err)
	}
}

func TestInstallationDoesNotMoveToADamagedRelease(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	source := poMCPPackage(t, testPackage(t, "moving-release", nil))
	authorPluginPackage(t, source)
	installed := r.installAndInspect(source, fixtureCommandKey("install-first-release"))
	if err := os.WriteFile(filepath.Join(source, "next.txt"), []byte("next release"), 0o600); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, source)
	staged := r.must(delivery.PluginsStage, r.stage(installed.ID, source), fixtureCommandKey("stage-next-release")).(*protocol.PluginInstallation)
	damageReleaseFile(t, cfg.stores.DataDirectory, "next.txt")

	r.mustFail(delivery.PluginsSelect, selectStaged(staged), fixtureCommandKey("select-damaged-release"), protocol.ErrReleaseUnavailable)
	if current := r.installation(installed.ID); current.Selected.Digest != installed.Selected.Digest || current.Realization != protocol.PluginRealizationAvailable {
		t.Fatalf("the refused switch changed the installation: %+v", current)
	}
}

// damageReleaseFile changes one byte of a sealed release file. The returned
// function puts the original file back.
func damageReleaseFile(t *testing.T, dataDirectory, name string) (repair func()) {
	t.Helper()
	var target string
	err := filepath.WalkDir(filepath.Join(dataDirectory, "plugins", "frame"), func(path string, _ fs.DirEntry, err error) error {
		if err == nil && filepath.ToSlash(path[max(0, len(path)-len(name)):]) == name {
			target = path
		}
		return err
	})
	if err != nil || target == "" {
		t.Fatalf("find release file %q: %v", name, err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	write := func(content []byte) {
		t.Helper()
		if err := os.Chmod(target, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, content, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(target, info.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}
	damaged := append([]byte(nil), original...)
	damaged[len(damaged)-1] ^= 1
	write(damaged)
	return func() { write(original) }
}

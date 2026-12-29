package bootstrap

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"
	"github.com/Tangerg/flame/sdk/go/plugin/releasecatalog"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestPluginTrackingStagesOnlyFromTheAuthorizedCatalog(t *testing.T) {
	first, _ := publisherRelease(t, "1.0.0")
	_, update := publisherRelease(t, "1.1.0")
	_, next := publisherRelease(t, "1.2.0")
	manual, pinned := publisherRelease(t, "1.3.0")
	_, later := publisherRelease(t, "1.4.0")
	_, mismatch := publisherRelease(t, "1.9.0")
	_, preview := publisherRelease(t, "1.8.0-rc.1")
	_, major := publisherRelease(t, "2.0.0")

	var catalog atomic.Pointer[[]releasecatalog.Entry]
	mismatchServed := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /catalog.json", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.MarshalWrite(w, map[string]any{"releases": *catalog.Load()})
	})
	for _, asset := range []catalogAsset{update, next, pinned, later, mismatch, preview, major} {
		mux.HandleFunc("GET /"+asset.entry.Version+".zip", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(asset.archive)
			if asset.entry.Version == mismatch.entry.Version {
				select {
				case mismatchServed <- struct{}{}:
				default:
				}
			}
		})
	}
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	publish := func(assets ...catalogAsset) {
		entries := make([]releasecatalog.Entry, 0, len(assets))
		for _, asset := range assets {
			entry := asset.entry
			entry.ArchiveURL = server.URL + "/" + entry.Version + ".zip"
			if entry.Version == "1.9.0" {
				entry.Version = "1.2.1"
			}
			entries = append(entries, entry)
		}
		catalog.Store(&entries)
	}
	publish(major, preview, update)

	cfg := testRuntimeConfig(t)
	cfg.pluginCatalogs = map[string]string{"test": server.URL + "/catalog.json"}
	cfg.releaseCatalog.Transport = server.Client().Transport
	cfg.releaseCheckEvery = 150 * time.Millisecond
	r := poMCPOpen(t, cfg)
	installed := r.installAndInspect(first, "install-release-tracking-fixture")
	watch := watchInstallationChanges(t, r)
	startTrackedRuntime(t, r)

	request := protocol.SetPluginReleaseTrackingRequest{ReleaseID: selectedRelease(installed.PluginInstallation), Version: installed.Version, CatalogID: new("test")}
	followed := r.must(delivery.PluginsSetReleaseTracking, request, "follow-original-catalog").(*protocol.PluginInstallation)
	if followed.FollowCatalogID != *request.CatalogID {
		t.Fatalf("catalog authorization: %+v", followed)
	}
	watch(installed.ID, installed.Selected.Digest, update.entry.Digest.String(), followed.FollowCatalogID)

	chosen := r.must(delivery.PluginsSelect, selectStaged(r.installation(installed.ID)), "select-reviewed-update").(*protocol.PluginInstallation)
	if chosen.Selected.Digest != update.entry.Digest.String() || chosen.FollowCatalogID != followed.FollowCatalogID {
		t.Fatalf("accepting an update of the followed catalog ended following: %+v", chosen)
	}

	publish(major, preview, mismatch, next)
	// A valid but older entry is never chosen as a fallback when the newest
	// candidate disagrees with its own publication. A later poll sees the fix.
	r = reopenPluginRuntime(t, r, &cfg)
	watch = watchInstallationChanges(t, r)
	startTrackedRuntime(t, r)
	select {
	case <-mismatchServed:
	case <-t.Context().Done():
		t.Fatal("waiting for the mislabelled archive was canceled")
	case <-time.After(10 * time.Second):
		t.Fatal("the restored authorization did not fetch the newest catalog entry")
	}
	publish(major, preview, next)
	watch(installed.ID, chosen.Selected.Digest, next.entry.Digest.String(), followed.FollowCatalogID)

	staged := r.must(delivery.PluginsStage, r.stage(installed.ID, manual), fixtureCommandKey("stage-manual-release")).(*protocol.PluginInstallation)
	publish(later, preview, major)
	r.must(delivery.PluginsSelect, selectStaged(staged), fixtureCommandKey("pin-manual-release"))
	r = reopenPluginRuntime(t, r, &cfg)
	startTrackedRuntime(t, r)
	r.must(delivery.PluginsSetReleaseTracking, request, "follow-original-catalog")
	if current := r.pluginInstallation(installed.ID); current.Selected.Digest != pinned.entry.Digest.String() ||
		current.Staged != nil || current.FollowCatalogID != "" {
		t.Fatalf("manual selection or receipt replay changed tracking: %+v", current)
	}
}

type catalogAsset struct {
	entry   releasecatalog.Entry
	archive []byte
}

func publisherRelease(t *testing.T, version string) (string, catalogAsset) {
	t.Helper()
	source := t.TempDir()
	manifest, err := json.Marshal(map[string]string{
		"$schema": packagefile.ManifestSchema, "name": "test.catalog", "version": version,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "plugin.json"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	release, err := pluginpackage.BuildRelease(t.Context(), source, plugin.Target{}, &archive, delivery.Contract().HasUnaryQuery)
	if err != nil {
		t.Fatal(err)
	}
	return source, catalogAsset{
		entry: releasecatalog.Entry{Package: release.Name(), Version: release.Version(),
			Digest: release.Digest(), ArchiveSHA256: framevalue.Hash(archive.Bytes())},
		archive: archive.Bytes(),
	}
}

func startTrackedRuntime(t *testing.T, r *poMCPRuntime) {
	t.Helper()
	r.startWorkers()
}

func watchInstallationChanges(t *testing.T, r *poMCPRuntime) func(string, string, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	subscription := r.Endpoint().Invoke(ctx, delivery.RuntimeWatch,
		protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicPlugins}}}, protocol.CommandOptions{})
	if subscription.Failure != nil {
		t.Fatal(subscription.Failure)
	}
	return func(id, selected, candidate, catalog string) {
		t.Helper()
		defer cancel()
		for _, err := range subscription.Events {
			if err != nil {
				t.Fatalf("wait for plugin %s candidate %s: %v", id, candidate, err)
			}
			current := r.pluginInstallation(id)
			if current.Selected.Digest != selected {
				t.Fatalf("tracking switched the selected release without approval: %+v", current)
			}
			if current.Staged != nil && current.Staged.Digest == candidate && current.FollowCatalogID == catalog {
				return
			}
		}
		t.Fatalf("plugin candidate %s was not observed: %+v", candidate, r.pluginInstallation(id))
	}
}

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

	"github.com/Tangerg/flame/packages/go-sdk/plugin/packagefile"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/releasecatalog"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/frame/value"
)

func TestRuntimeFollowsOnlyTheAuthorizedPluginCatalog(t *testing.T) {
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

	cfg := poMCPConfig(t)
	cfg.releaseCatalog.Transport = server.Client().Transport
	cfg.releaseCheckEvery = 150 * time.Millisecond
	r := poMCPOpen(t, cfg)
	installed := r.installAndInspect(first, "install-release-tracking-fixture")
	watch := watchInstallationChanges(t, r)
	startTrackedRuntime(t, r)
	request := protocol.SetPluginReleaseTrackingRequest{
		InstallationID: installed.ID, Digest: installed.Selected.Digest,
		Catalog: new(server.URL + "/catalog.json"),
	}
	followed := r.must(delivery.PluginsSetReleaseTracking, request, "follow-original-catalog").(*protocol.PluginReleaseTracking)
	if followed.Catalog != *request.Catalog {
		t.Fatalf("catalog authorization: %+v", followed)
	}
	watch(installed.ID, update.entry.Digest.String(), followed.Catalog)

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
	watch(installed.ID, next.entry.Digest.String(), followed.Catalog)

	staged := r.must(delivery.PluginsStage, protocol.StagePluginRequest{InstallationID: installed.ID, Source: manual}, "stage-manual-release").(*protocol.PluginReleaseRef)
	publish(later, preview, major)
	r.must(delivery.PluginsSelect, *staged, "pin-manual-release")
	r = reopenPluginRuntime(t, r, &cfg)
	startTrackedRuntime(t, r)
	r.must(delivery.PluginsSetReleaseTracking, request, "follow-original-catalog")
	if current := r.pluginInstallation(installed.ID); current.Selected.Digest != pinned.entry.Digest.String() ||
		current.Staged != nil || current.FollowCatalog != "" {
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
	if err := os.WriteFile(filepath.Join(source, "plugin.json"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	release, err := pluginpackage.BuildRelease(t.Context(), source, pluginpackage.BuildTarget{}, &archive, delivery.Contract().HasUnaryQuery)
	if err != nil {
		t.Fatal(err)
	}
	return source, catalogAsset{
		entry: releasecatalog.Entry{Package: release.Manifest.Package, Version: release.Manifest.Version,
			Digest: release.Digest, ArchiveSHA256: value.Hash(archive.Bytes())},
		archive: archive.Bytes(),
	}
}

func startTrackedRuntime(t *testing.T, r *poMCPRuntime) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	r.host.lifetime.stopRuntime = cancel
	r.host.lifetime.workersDone = r.host.application.startWorkers(ctx)
}

func watchInstallationChanges(t *testing.T, r *poMCPRuntime) func(string, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	subscription := r.endpoint.Invoke(ctx, delivery.RuntimeSubscribe,
		protocol.RuntimeSubscribeRequest{Topics: []protocol.RuntimeTopic{protocol.TopicPluginsChanged}}, protocol.CallMetadata{})
	if subscription.Failure != nil {
		t.Fatal(subscription.Failure)
	}
	return func(id, digest, catalog string) {
		t.Helper()
		defer cancel()
		for _, err := range subscription.Events {
			if err != nil {
				t.Fatalf("wait for plugin %s selection %s: %v", id, digest, err)
			}
			current := r.pluginInstallation(id)
			if current.Selected.Digest == digest && current.FollowCatalog == catalog && current.Staged == nil {
				return
			}
		}
		t.Fatalf("plugin selection %s was not observed: %+v", digest, r.pluginInstallation(id))
	}
}

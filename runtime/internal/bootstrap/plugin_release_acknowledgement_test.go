package bootstrap

import (
	"errors"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func releaseChoiceSource(t *testing.T, contents string) (string, framevalue.Digest) {
	t.Helper()
	source := poMCPPackage(t, map[string]string{
		testManifestPath: `{"$schema":"https://agent-plugins.org/schemas/1.0.0/plugin.schema.json","name":"review-package","version":"1.0.0"}`,
		"notes.txt":      contents,
	})
	return source, authorPluginPackage(t, source)
}

func TestPluginStagingCommitsWithItsOriginalAcknowledgement(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	original, _ := releaseChoiceSource(t, "original")
	installed := r.installAndInspect(original, "install-for-staging")
	source, digest := releaseChoiceSource(t, "first candidate")
	request := protocol.StagePluginRequest{InstallationID: installed.ID, Source: source}
	const key = "stage-original-candidate"
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	failed := r.Endpoint().Invoke(t.Context(), delivery.PluginsStage, request, protocol.CallMetadata{
		IdempotencyKey: key, RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)},
	})
	allowReceipt()
	if failed.Failure == nil {
		t.Fatal("staging succeeded with a refused receipt")
	}
	if _, err := cfg.stores.PluginReleases.Get(t.Context(), digest); !errors.Is(err, plugin.ErrNotFound) {
		t.Fatalf("refused stage left release %s in the catalog: %v", digest, err)
	}

	r = reopenPluginRuntime(t, r, &cfg)
	if current := r.pluginInstallation(installed.ID); current.Staged != nil || current.Selected.Digest != installed.Selected.Digest {
		t.Fatal("a candidate escaped the staging acknowledgement transaction")
	}
	first := r.must(delivery.PluginsStage, request, key).(*protocol.PluginReleaseRef)
	replacementSource, _ := releaseChoiceSource(t, "second candidate")
	replacement := protocol.StagePluginRequest{InstallationID: installed.ID, Source: replacementSource}
	second := r.must(delivery.PluginsStage, replacement, "stage-new-candidate").(*protocol.PluginReleaseRef)
	replayed := r.must(delivery.PluginsStage, request, key).(*protocol.PluginReleaseRef)
	if first.InstallationID != installed.ID || second.InstallationID != installed.ID || first.Digest == second.Digest || *replayed != *first {
		t.Fatal("staging lost an exact candidate identity")
	}
	if current := r.pluginInstallation(installed.ID); current.Staged == nil || current.Staged.Digest != second.Digest || current.Selected.Digest != installed.Selected.Digest {
		t.Fatal("staging replay displaced the later candidate")
	}
}

func TestPluginSelectionCommitsWithItsOriginalAcknowledgement(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	original, _ := releaseChoiceSource(t, "original")
	installed := r.installAndInspect(original, "install-for-selection")
	stage := func(contents, key string) protocol.PluginReleaseRef {
		t.Helper()
		source, _ := releaseChoiceSource(t, contents)
		return *r.must(delivery.PluginsStage, protocol.StagePluginRequest{InstallationID: installed.ID, Source: source}, key).(*protocol.PluginReleaseRef)
	}
	request := stage("approved candidate", "stage-for-selection")
	const key = "select-approved-candidate"
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	failed := r.Endpoint().Invoke(t.Context(), delivery.PluginsSelect, request, protocol.CallMetadata{
		IdempotencyKey: key, RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)},
	})
	allowReceipt()
	if failed.Failure == nil {
		t.Fatal("selection succeeded with a refused receipt")
	}

	r = reopenPluginRuntime(t, r, &cfg)
	if current := r.pluginInstallation(installed.ID); current.Selected.Digest != installed.Selected.Digest || current.Staged == nil || current.Staged.Digest != request.Digest {
		t.Fatal("the selected release and staged slot changed after a refused receipt")
	}
	first := r.must(delivery.PluginsSelect, request, key).(*protocol.PluginReleaseRef)
	second := stage("later candidate", "stage-after-selection")
	r.must(delivery.PluginsSelect, second, "select-later-candidate")
	replayed := r.must(delivery.PluginsSelect, request, key).(*protocol.PluginReleaseRef)
	if *first != request || *replayed != request {
		t.Fatal("selection did not retain its approved digest")
	}
	if current := r.pluginInstallation(installed.ID); current.Selected.Digest != second.Digest || current.Staged != nil {
		t.Fatal("selection replay changed the later release")
	}
	stale := r.Endpoint().Invoke(t.Context(), delivery.PluginsSelect, request, protocol.CallMetadata{
		IdempotencyKey: "new-selection-of-old-release", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)},
	})
	if !errors.Is(stale.Failure, protocol.ErrPluginStale) {
		t.Fatalf("selection of a consumed candidate returned %v", stale.Failure)
	}
}

package bootstrap

import (
	"errors"
	"reflect"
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
	installed := r.installAndInspect(original, fixtureCommandKey("install-for-staging"))
	source, digest := releaseChoiceSource(t, "first candidate")
	request := r.stage(installed.ID, source)
	const key = "stage-original-candidate"
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	failed := r.Endpoint().Invoke(t.Context(), delivery.PluginsStage, request, protocol.CommandOptions{
		IdempotencyKey: key})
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
	first := r.must(delivery.PluginsStage, request, key).(*protocol.PluginInstallation)
	replacementSource, _ := releaseChoiceSource(t, "second candidate")
	replacement := r.stage(installed.ID, replacementSource)
	second := r.must(delivery.PluginsStage, replacement, fixtureCommandKey("stage-new-candidate")).(*protocol.PluginInstallation)
	replayed := r.must(delivery.PluginsStage, request, key).(*protocol.PluginInstallation)
	if first.ID != installed.ID || second.ID != installed.ID || first.Staged.Digest == second.Staged.Digest || !reflect.DeepEqual(replayed, first) {
		t.Fatal("staging lost an exact candidate identity")
	}
	if current := r.pluginInstallation(installed.ID); current.Staged == nil || current.Staged.Digest != second.Staged.Digest || current.Selected.Digest != installed.Selected.Digest {
		t.Fatal("staging replay displaced the later candidate")
	}
}

func TestPluginSelectionCommitsWithItsOriginalAcknowledgement(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	original, _ := releaseChoiceSource(t, "original")
	installed := r.installAndInspect(original, fixtureCommandKey("install-for-selection"))
	stage := func(contents, key string) protocol.SelectPluginRequest {
		t.Helper()
		source, _ := releaseChoiceSource(t, contents)
		return selectStaged(r.must(delivery.PluginsStage, r.stage(installed.ID, source), key).(*protocol.PluginInstallation))
	}
	request := stage("approved candidate", fixtureCommandKey("stage-for-selection"))
	const key = "select-approved-candidate"
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	failed := r.Endpoint().Invoke(t.Context(), delivery.PluginsSelect, request, protocol.CommandOptions{
		IdempotencyKey: key})
	allowReceipt()
	if failed.Failure == nil {
		t.Fatal("selection succeeded with a refused receipt")
	}

	r = reopenPluginRuntime(t, r, &cfg)
	if current := r.pluginInstallation(installed.ID); current.Selected.Digest != installed.Selected.Digest || current.Staged == nil || current.Staged.Digest != request.Release {
		t.Fatal("the selected release and staged slot changed after a refused receipt")
	}
	first := r.must(delivery.PluginsSelect, request, key).(*protocol.PluginInstallation)
	second := stage("later candidate", fixtureCommandKey("stage-after-selection"))
	r.must(delivery.PluginsSelect, second, "select-later-candidate")
	replayed := r.must(delivery.PluginsSelect, request, key).(*protocol.PluginInstallation)
	if selectedRelease(first) != request.ReleaseID || !reflect.DeepEqual(replayed, first) {
		t.Fatal("selection did not retain its approved digest")
	}
	if current := r.pluginInstallation(installed.ID); current.Selected.Digest != second.Release || current.Staged != nil {
		t.Fatal("selection replay changed the later release")
	}
	stale := r.Endpoint().Invoke(t.Context(), delivery.PluginsSelect, request, protocol.CommandOptions{
		IdempotencyKey: "new-selection-of-old-release"})
	if !errors.Is(stale.Failure, protocol.ErrVersionConflict) {
		t.Fatalf("selection of a consumed candidate returned %v", stale.Failure)
	}
}

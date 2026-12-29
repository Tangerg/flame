package runtime

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/frame/runtime/distribution"
)

func TestPluginMutationsReclaimReleasedContentAndPreserveSharedReleases(t *testing.T) {
	ctx := t.Context()
	cfg := isolatedConfig(t)
	binding := openTestRuntime(t, cfg)
	content := filepath.Join(cfg.DataDirectory, "plugins", "frame")
	options := func() protocol.CommandOptions { return protocol.CommandOptions{IdempotencyKey: rand.Text()} }

	upload := func(data []byte) protocol.PackageSource {
		t.Helper()
		result, err := binding.StageContent(ctx, protocol.Upload{Scope: binding.instance.Endpoint().Scope(ctx), Key: rand.Text(), Purpose: "package", Data: data, MediaType: "application/zip"})
		if err != nil {
			t.Fatal(err)
		}
		return protocol.PackageSource{Kind: protocol.PackageUpload, Ref: result.Value.Ref, SHA256: result.Value.SHA256}
	}
	source := func(dir string) protocol.PackageSource {
		t.Helper()
		data, err := packagefile.Archive(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		return upload(data)
	}
	const packageName = "test.release-ownership"
	initialSource, _ := buildContentRelease(t, packageName, "selected")
	first, err := binding.InstallPlugin(ctx, protocol.InstallPluginRequest{Source: source(initialSource)}, options())
	if err != nil {
		t.Fatal(err)
	}
	first, err = binding.SetPluginEnablement(ctx, protocol.SetPluginEnablementRequest{ReleaseID: protocol.ReleaseID{InstallationID: first.ID, Release: first.Selected.Digest}, Version: first.Version, Enabled: true}, options())
	if err != nil {
		t.Fatal(err)
	}

	t.Run("invalid_Flame_declaration", func(t *testing.T) {
		// Frame can verify this archive before Flame looks for its own declaration.
		var archive bytes.Buffer
		release, err := distribution.Build(t.Context(), t.TempDir(), distribution.Manifest{
			Package: "test.neutral-only", Version: "1.0.0",
		}, &archive)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := binding.InstallPlugin(t.Context(), protocol.InstallPluginRequest{Source: upload(archive.Bytes())}, options()); !errors.Is(err, protocol.ErrPackageInvalid) {
			t.Fatalf("install neutral-only archive = %v", err)
		}
		requireReleaseContent(t, content, release.Digest.String(), false)
	})
	t.Run("refused_stage", func(t *testing.T) {
		ctx := t.Context()
		refused, digest := buildContentRelease(t, "test.other-package", "refused")
		stage := protocol.StagePluginRequest{InstallationID: first.ID, Version: first.Version, Source: source(refused)}
		_, err := binding.StagePlugin(ctx, stage, options())
		if !errors.Is(err, protocol.ErrPackageInvalid) || !strings.Contains(protocol.ProjectError(err).Problem().Message, "test.other-package") {
			t.Fatalf("stage an unrelated package = %v", err)
		}
		requireReleaseContent(t, content, digest, false)

		sibling, err := binding.InstallPlugin(ctx, protocol.InstallPluginRequest{Source: source(refused)}, options())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := binding.StagePlugin(ctx, stage, options()); !errors.Is(err, protocol.ErrPackageInvalid) {
			t.Fatalf("stage an installed sibling package = %v", err)
		}
		requireReleaseContent(t, content, digest, true)
		if _, err := binding.UninstallPlugin(ctx, protocol.UninstallPluginRequest{InstallationID: sibling.ID, Version: sibling.Version}, options()); err != nil {
			t.Fatal(err)
		}
		requireReleaseContent(t, content, digest, false)
	})

	initialDigest := first.Selected.Digest
	second, err := binding.InstallPlugin(ctx, protocol.InstallPluginRequest{Source: source(initialSource)}, options())
	if err != nil {
		t.Fatal(err)
	}
	stage := func(installation *protocol.PluginInstallation, contents string) *protocol.PluginInstallation {
		t.Helper()
		path, _ := buildContentRelease(t, packageName, contents)
		result, err := binding.StagePlugin(ctx, protocol.StagePluginRequest{InstallationID: installation.ID, Version: installation.Version, Source: source(path)}, options())
		if err != nil {
			t.Fatal(err)
		}
		*installation = *result
		return result
	}
	previous := stage(first, "shared stage")
	stage(second, "shared stage")
	replacement := stage(first, "replacement stage")
	requireReleaseContent(t, content, previous.Staged.Digest, true)
	siblingStage := stage(second, "sibling stage")
	requireReleaseContent(t, content, previous.Staged.Digest, false)
	first, err = binding.SelectPlugin(ctx, protocol.SelectPluginRequest{ReleaseID: protocol.ReleaseID{InstallationID: first.ID, Release: replacement.Staged.Digest}, Version: replacement.Version}, options())
	if err != nil {
		t.Fatal(err)
	}
	requireReleaseContent(t, content, initialDigest, true)
	if _, err := binding.UninstallPlugin(ctx, protocol.UninstallPluginRequest{InstallationID: second.ID, Version: second.Version}, options()); err != nil {
		t.Fatal(err)
	}
	requireReleaseContent(t, content, initialDigest, false)
	requireReleaseContent(t, content, siblingStage.Staged.Digest, false)
	declined := stage(first, "declined stage")
	kept, err := binding.SelectPlugin(ctx, protocol.SelectPluginRequest{ReleaseID: protocol.ReleaseID{InstallationID: first.ID, Release: first.Selected.Digest}, Version: first.Version}, options())
	if err != nil {
		t.Fatal(err)
	}
	if kept.Staged != nil || kept.Selected.Digest != first.Selected.Digest {
		t.Fatalf("keeping the current release left %+v", kept)
	}
	requireReleaseContent(t, content, declined.Staged.Digest, false)
	requireReleaseContent(t, content, kept.Selected.Digest, true)
	first = kept
	staged := stage(first, "removed stage")
	first, err = binding.SetPluginEnablement(ctx, protocol.SetPluginEnablementRequest{ReleaseID: protocol.ReleaseID{InstallationID: first.ID, Release: first.Selected.Digest}, Version: first.Version, Enabled: false}, options())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := binding.UninstallPlugin(ctx, protocol.UninstallPluginRequest{InstallationID: first.ID, Version: first.Version}, options()); err != nil {
		t.Fatal(err)
	}
	requireReleaseContent(t, content, replacement.Staged.Digest, false)
	requireReleaseContent(t, content, staged.Staged.Digest, false)
}

func requireReleaseContent(t *testing.T, directory, digest string, present bool) {
	t.Helper()
	info, err := os.Stat(filepath.Join(directory, digest))
	if present && (err != nil || !info.IsDir()) {
		t.Fatalf("release %s is missing content: %v", digest, err)
	}
	if !present && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("release %s still has content: %v", digest, err)
	}
}

func buildContentRelease(t *testing.T, name, contents string) (source, digest string) {
	t.Helper()
	source = t.TempDir()
	const manifest = `{"$schema":"https://agent-plugins.org/schemas/1.0.0/plugin.schema.json","name":%q,"version":"1.0.0"}`
	if err := os.WriteFile(filepath.Join(source, "plugin.json"), fmt.Appendf(nil, manifest, name), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "notes.txt"), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	release, err := pluginpackage.BuildRelease(t.Context(), source, plugin.Target{}, io.Discard, delivery.Contract().HasUnaryQuery)
	if err != nil {
		t.Fatal(err)
	}
	return source, release.Digest().String()
}

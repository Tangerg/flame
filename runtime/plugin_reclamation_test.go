package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/frame/sdk/go/distribution"
)

func TestPluginMutationsReclaimReleasedContentAndPreserveSharedReleases(t *testing.T) {
	ctx := t.Context()
	binding, content := openPluginReclamationRuntime(t)
	options := protocol.CommandOptions{}
	const packageName = "test.release-ownership"
	initialSource, _ := buildContentRelease(t, packageName, "selected")
	first, err := binding.InstallPlugin(ctx, protocol.InstallPluginRequest{Source: initialSource}, options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := binding.SetPluginEnablement(ctx, protocol.SetPluginEnablementRequest{InstallationID: first.InstallationID, Enabled: true}, options); err != nil {
		t.Fatal(err)
	}

	second, err := binding.InstallPlugin(ctx, protocol.InstallPluginRequest{Source: initialSource}, options)
	if err != nil {
		t.Fatal(err)
	}
	stage := func(installation, contents string) *protocol.PluginReleaseRef {
		t.Helper()
		source, _ := buildContentRelease(t, packageName, contents)
		result, err := binding.StagePlugin(ctx, protocol.StagePluginRequest{InstallationID: installation, Source: source}, options)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	previous := stage(first.InstallationID, "shared stage")
	stage(second.InstallationID, "shared stage")
	replacement := stage(first.InstallationID, "replacement stage")
	requireReleaseContent(t, content, previous.Digest, true)
	siblingStage := stage(second.InstallationID, "sibling stage")
	requireReleaseContent(t, content, previous.Digest, false)
	if _, err := binding.SelectPlugin(ctx, *replacement, options); err != nil {
		t.Fatal(err)
	}
	requireReleaseContent(t, content, first.Digest, true)
	if err := binding.UninstallPlugin(ctx, protocol.PluginRequest{InstallationID: second.InstallationID}, options); err != nil {
		t.Fatal(err)
	}
	requireReleaseContent(t, content, first.Digest, false)
	requireReleaseContent(t, content, siblingStage.Digest, false)
	staged := stage(first.InstallationID, "removed stage")
	if err := binding.UninstallPlugin(ctx, protocol.PluginRequest{InstallationID: first.InstallationID}, options); err != nil {
		t.Fatal(err)
	}
	requireReleaseContent(t, content, replacement.Digest, false)
	requireReleaseContent(t, content, staged.Digest, false)
}

func TestRejectedPluginCandidatesReleaseTheirContent(t *testing.T) {
	binding, content := openPluginReclamationRuntime(t)
	options := protocol.CommandOptions{}
	t.Run("invalid Flame declaration", func(t *testing.T) {
		// Frame can verify this archive before Flame looks for its own declaration.
		var archive bytes.Buffer
		release, err := distribution.Build(t.Context(), t.TempDir(), distribution.Manifest{
			Package: "test.neutral-only", Version: "1.0.0",
		}, &archive)
		if err != nil {
			t.Fatal(err)
		}
		source := filepath.Join(t.TempDir(), "neutral.zip")
		if err := os.WriteFile(source, archive.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := binding.InstallPlugin(t.Context(), protocol.InstallPluginRequest{Source: source}, options); !errors.Is(err, protocol.ErrInvalidParams) {
			t.Fatalf("install neutral-only archive = %v", err)
		}
		requireReleaseContent(t, content, release.Digest.String(), false)
	})
	t.Run("refused stage", func(t *testing.T) {
		ctx := t.Context()
		source, _ := buildContentRelease(t, "test.selected-release", "selected")
		installed, err := binding.InstallPlugin(ctx, protocol.InstallPluginRequest{Source: source}, options)
		if err != nil {
			t.Fatal(err)
		}
		refused, digest := buildContentRelease(t, "test.other-package", "refused")
		stage := protocol.StagePluginRequest{InstallationID: installed.InstallationID, Source: refused}
		if _, err := binding.StagePlugin(ctx, stage, options); !errors.Is(err, protocol.ErrInvalidParams) {
			t.Fatalf("stage an unrelated package = %v", err)
		}
		requireReleaseContent(t, content, digest, false)

		if _, err := binding.InstallPlugin(ctx, protocol.InstallPluginRequest{Source: refused}, options); err != nil {
			t.Fatal(err)
		}
		if _, err := binding.StagePlugin(ctx, stage, options); !errors.Is(err, protocol.ErrInvalidParams) {
			t.Fatalf("stage an installed sibling package = %v", err)
		}
		requireReleaseContent(t, content, digest, true)
	})
}

func openPluginReclamationRuntime(t *testing.T) (*Runtime, string) {
	t.Helper()
	t.Setenv("FLAME_PROVIDER", "anthropic")
	t.Setenv("FLAME_MODEL", "claude-opus-5")
	for _, name := range []string{"FLAME_APIKEY", "FLAME_BASEURL", "ANTHROPIC_API_KEY", "FLAME_MCP_SERVERS"} {
		t.Setenv(name, "")
	}
	cfg := Config{
		DataDirectory:        testsupport.TempDirectory(t),
		UserHomePath:         testsupport.TempDirectory(t),
		DefaultWorkspacePath: testsupport.TempDirectory(t),
		ConfigDirectories:    []string{testsupport.TempDirectory(t)},
	}
	binding, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := binding.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return binding, filepath.Join(cfg.DataDirectory, "plugins", "frame")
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
	if err := os.WriteFile(filepath.Join(source, "plugin.json"), fmt.Appendf(nil, manifest, name), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "notes.txt"), []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	release, err := pluginpackage.BuildRelease(t.Context(), source, pluginpackage.BuildTarget{}, io.Discard, delivery.Contract().HasUnaryQuery)
	if err != nil {
		t.Fatal(err)
	}
	return source, release.Digest.String()
}

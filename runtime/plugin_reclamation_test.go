package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
)

func TestPluginMutationsReclaimOnlyReleasedContent(t *testing.T) {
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
	ctx := t.Context()
	binding, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := binding.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
	content := filepath.Join(cfg.DataDirectory, "plugins", "frame")
	requireContent := func(digest string, present bool) {
		t.Helper()
		info, err := os.Stat(filepath.Join(content, digest))
		if present && (err != nil || !info.IsDir()) {
			t.Fatalf("release %s is missing usable content: %v", digest, err)
		}
		if !present && !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("release %s still has content: %v", digest, err)
		}
	}
	options := protocol.CommandOptions{}
	const packageName = "test.release-ownership"
	initialSource, _ := buildContentRelease(t, packageName, "selected")
	first, err := binding.InstallPlugin(ctx, protocol.InstallPluginRequest{Source: initialSource}, options)
	if err != nil {
		t.Fatal(err)
	}
	orphanSource, orphan := buildContentRelease(t, "test.unrelated-release", "refused")
	if _, err := binding.StagePlugin(ctx, protocol.StagePluginRequest{InstallationID: first.InstallationID, Source: orphanSource}, options); err == nil {
		t.Fatal("staging a different package was accepted")
	}
	requireContent(orphan, true)
	if _, err := binding.SetPluginEnablement(ctx, protocol.SetPluginEnablementRequest{InstallationID: first.InstallationID, Enabled: true}, options); err != nil {
		t.Fatal(err)
	}
	requireContent(orphan, true)

	second, err := binding.InstallPlugin(ctx, protocol.InstallPluginRequest{Source: initialSource}, options)
	if err != nil {
		t.Fatal(err)
	}
	stage := func(contents string) *protocol.PluginReleaseRef {
		t.Helper()
		source, _ := buildContentRelease(t, packageName, contents)
		result, err := binding.StagePlugin(ctx, protocol.StagePluginRequest{InstallationID: first.InstallationID, Source: source}, options)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	previous := stage("previous stage")
	replacement := stage("replacement stage")
	requireContent(previous.Digest, false)
	if _, err := binding.SelectPlugin(ctx, *replacement, options); err != nil {
		t.Fatal(err)
	}
	requireContent(first.Digest, true)
	if err := binding.UninstallPlugin(ctx, protocol.PluginRequest{InstallationID: second.InstallationID}, options); err != nil {
		t.Fatal(err)
	}
	requireContent(first.Digest, false)
	staged := stage("removed stage")
	if err := binding.UninstallPlugin(ctx, protocol.PluginRequest{InstallationID: first.InstallationID}, options); err != nil {
		t.Fatal(err)
	}
	requireContent(replacement.Digest, false)
	requireContent(staged.Digest, false)
	requireContent(orphan, true)

	if err := binding.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	binding = reopened
	requireContent(orphan, false)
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
	release, err := pluginpackage.BuildRelease(t.Context(), source, pluginpackage.BuildTarget{}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	return source, release.Digest.String()
}

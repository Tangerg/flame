package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const (
	fixturePluginName    = "mcp-fixture"
	fixturePluginCommand = "./bin/" + fixturePluginName
)

func preparePluginFixture(ctx context.Context, destination string) error {
	_, file, _, _ := goruntime.Caller(0)
	command := exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags=-s -w", "-o", destination, "./testdata/"+fixturePluginName)
	command.Dir = filepath.Join(filepath.Dir(file), "../..")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	return command.Run()
}

// copyProjectPackage copies a plugin project's package resources and compiles
// its component into the copy, as the release builder does.
func copyProjectPackage(t *testing.T, project, destination string) {
	t.Helper()
	if err := os.CopyFS(destination, os.DirFS(filepath.Join(project, "package"))); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(project, "component", "component.tsx")); errors.Is(err, fs.ErrNotExist) {
		return
	} else if err != nil {
		t.Fatal(err)
	}
	_, file, _, _ := goruntime.Caller(0)
	builder := filepath.Join(filepath.Dir(file), "../../../tooling/plugins/build-components.mjs")
	command := exec.CommandContext(t.Context(), "node", builder, "--project", project, "--resources", destination)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile %s component: %v\n%s", project, err, output)
	}
}

func testMCPServer(endpoint string) map[string]any {
	return map[string]any{"type": "stdio", "command": fixturePluginCommand, "args": []string{"proxy", endpoint}}
}

func testMCPServerJSON(t *testing.T, endpoint string) string {
	t.Helper()
	data, err := json.Marshal(testMCPServer(endpoint))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func publishTestBackend(t *testing.T, server *sdk.Server) {
	t.Helper()
	backend, err := pluginmcp.NewBackend(server)
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.Publish(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = backend.Close() })
}

func authorPluginPackage(t *testing.T, source string) framevalue.Digest {
	t.Helper()
	declaration, err := os.ReadFile(filepath.Join(source, "mcp.json"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if strings.Contains(string(declaration), fixturePluginCommand) {
		binary, err := os.ReadFile(filepath.Join(filepath.Dir(firstPartyPackages), fixturePluginName))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(source, "bin"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(source, "bin", fixturePluginName), binary, 0700); err != nil {
			t.Fatal(err)
		}
	}
	release, err := pluginpackage.BuildRelease(t.Context(), source, pluginpackage.BuildTarget{OS: goruntime.GOOS, Arch: goruntime.GOARCH}, io.Discard, delivery.Contract().HasUnaryQuery)
	if err != nil {
		t.Fatalf("author plugin release: %v", err)
	}
	return release.Digest
}

package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	framevalue "github.com/Tangerg/frame/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const (
	fixturePluginName    = "mcp-fixture"
	fixturePluginCommand = "./bin/" + fixturePluginName
)

func preparePluginFixture(ctx context.Context, destination string) error {
	_, file, _, _ := goruntime.Caller(0)
	command := exec.CommandContext(ctx, filepath.Join(goruntime.GOROOT(), "bin", "go"), "build", "-trimpath", "-ldflags=-s -w", "-o", destination, "./testdata/"+fixturePluginName)
	command.Dir = filepath.Join(filepath.Dir(file), "../..")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	return command.Run()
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

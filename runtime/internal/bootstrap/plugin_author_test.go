package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const (
	fixturePluginName  = "backend-fixture"
	fixturePluginEntry = "bin/" + fixturePluginName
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

const (
	testManifestPath    = "plugin.json"
	testDeclarationPath = "io.github.tangerg.flame/declaration.json"
)

// serveTestBackend serves unit from the test process and returns its managed
// backend entry.
func serveTestBackend(t *testing.T, unit backend.Unit) map[string]any {
	t.Helper()
	return relayBackend(unit.Name, listenTestBackend(t, func(ctx context.Context, connection net.Conn) {
		_ = backend.ServeChannel(ctx, connection, unit)
	}))
}

// listenTestBackend accepts each backend process the test Runtime starts
// through relayBackend and returns the address it listens on.
func listenTestBackend(t *testing.T, serve func(context.Context, net.Conn)) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// t.Context ends before cleanups run, but a Runtime closed in a later
	// registered cleanup still closes its units over this wire.
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	var served sync.WaitGroup
	served.Go(func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			served.Go(func() { serve(ctx, connection) })
		}
	})
	t.Cleanup(func() {
		cancel()
		_ = listener.Close()
		served.Wait()
	})
	return listener.Addr().String()
}

// relayBackend is the managed backend entry whose process relays the real
// wire to a unit served at address, so a test can hold the unit in process.
func relayBackend(name, address string) map[string]any {
	return map[string]any{"id": name, "runtime": "native", "entry": fixturePluginEntry, "args": []string{"proxy", address}}
}

// testPackage returns the files of a package whose Flame declaration holds
// fields, such as managedBackends and contributions.
func testPackage(t *testing.T, name string, fields map[string]any) map[string]string {
	t.Helper()
	manifest, err := json.Marshal(map[string]any{
		"$schema": "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json", "name": name, "version": "1.0.0",
		"extensions": map[string]any{"io.github.tangerg.flame": map[string]any{"declaration": testDeclarationPath}},
	})
	if err != nil {
		t.Fatal(err)
	}
	declaration := map[string]any{"protocol": plugincontract.Protocol}
	maps.Copy(declaration, fields)
	encoded, err := json.Marshal(declaration)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{testManifestPath: string(manifest), testDeclarationPath: string(encoded)}
}

// replaceManagedBackend replaces the startup of the package's backend that
// carries the same id.
func replaceManagedBackend(t *testing.T, source string, replacement map[string]any) {
	t.Helper()
	path := filepath.Join(source, testDeclarationPath)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var declaration map[string]any
	if err := json.Unmarshal(data, &declaration); err != nil {
		t.Fatal(err)
	}
	backends, _ := declaration["managedBackends"].([]any)
	index := slices.IndexFunc(backends, func(entry any) bool { return entry.(map[string]any)["id"] == replacement["id"] })
	if index < 0 {
		t.Fatalf("package declares no backend %v", replacement["id"])
	}
	backends[index] = replacement
	if data, err = json.Marshal(declaration); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func authorPluginPackage(t *testing.T, source string) framevalue.Digest {
	t.Helper()
	declaration, err := os.ReadFile(filepath.Join(source, testDeclarationPath))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if strings.Contains(string(declaration), fixturePluginEntry) {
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

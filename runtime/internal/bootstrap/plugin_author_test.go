package bootstrap

import (
	"context"
	"encoding/json/jsontext"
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
	probeName          = "managed-message-loss"
	fixturePluginEntry = "bin/" + fixturePluginName
)

func preparePluginFixtures(ctx context.Context, directory string) error {
	_, file, _, _ := goruntime.Caller(0)
	command := exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags=-s -w", "-o", directory, "./testdata/"+fixturePluginName, "./internal/bootstrap/testdata/"+probeName)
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

type fixtureBackend struct {
	ID      string   `json:"id"`
	Runtime string   `json:"runtime"`
	Entry   string   `json:"entry"`
	Args    []string `json:"args"`
}

func fixtureBackends(t *testing.T, declaration map[string]jsontext.Value) []fixtureBackend {
	t.Helper()
	var backends []fixtureBackend
	if data, ok := declaration["managedBackends"]; ok {
		if err := json.Unmarshal(data, &backends); err != nil {
			t.Fatal(err)
		}
	}
	return backends
}

// These packages expose one native process. Keep its declared identity and
// route the transport through a fixture in the test distribution.
func instrumentBackend(t *testing.T, source string, configure func(id, entry string) map[string]any) {
	t.Helper()
	path := filepath.Join(source, testDeclarationPath)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var declaration map[string]jsontext.Value
	if err := json.Unmarshal(data, &declaration); err != nil {
		t.Fatal(err)
	}
	backends := fixtureBackends(t, declaration)
	if len(backends) != 1 || backends[0].Runtime != "native" || len(backends[0].Args) != 0 {
		t.Fatalf("expected one native backend without arguments in %s", path)
	}
	original := backends[0]
	declaration["managedBackends"], err = json.Marshal([]any{configure(original.ID, original.Entry)})
	if err != nil {
		t.Fatal(err)
	}
	data, err = json.Marshal(declaration)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, source)
}

type messageFault struct {
	method, tool, mode string
}

func probeBackend(t *testing.T, source string, fault messageFault) string {
	t.Helper()
	evidence := filepath.Join(t.TempDir(), "message")
	instrumentBackend(t, source, func(id, entry string) map[string]any {
		return map[string]any{
			"id": id, "runtime": "native", "entry": "bin/" + probeName,
			"args": []string{evidence, "./" + entry, fault.method, fault.tool, fault.mode},
		}
	})
	return evidence
}

func probeFirstParty(t *testing.T, name string, fault messageFault) (string, string) {
	t.Helper()
	source := filepath.Join(t.TempDir(), name)
	if err := os.CopyFS(source, os.DirFS(filepath.Join(firstPartyPackages, name))); err != nil {
		t.Fatal(err)
	}
	return source, probeBackend(t, source, fault)
}

func authorPluginPackage(t *testing.T, source string) framevalue.Digest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(source, testDeclarationPath))
	var declaration map[string]jsontext.Value
	if err == nil {
		if err := json.Unmarshal(data, &declaration); err != nil {
			t.Fatal(err)
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, backend := range fixtureBackends(t, declaration) {
		if backend.Entry != fixturePluginEntry && backend.Entry != "bin/"+probeName {
			continue
		}
		name := filepath.Base(backend.Entry)
		binary, err := os.ReadFile(filepath.Join(filepath.Dir(firstPartyPackages), name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(source, "bin"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(source, "bin", name), binary, 0700); err != nil {
			t.Fatal(err)
		}
	}
	release, err := pluginpackage.BuildRelease(t.Context(), source, pluginpackage.BuildTarget{OS: goruntime.GOOS, Arch: goruntime.GOARCH}, io.Discard, delivery.Contract().HasUnaryQuery)
	if err != nil {
		t.Fatalf("author plugin release: %v", err)
	}
	return release.Digest
}

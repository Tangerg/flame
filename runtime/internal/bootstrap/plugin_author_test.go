package bootstrap

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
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
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const (
	fixturePluginName  = "backend-fixture"
	probeName          = "managed-message-loss"
	fixturePluginEntry = "bin/" + fixturePluginName
)

func fixturePath(name string) string {
	return filepath.Join(filepath.Dir(firstPartyPackages), name)
}

func preparePluginFixtures(ctx context.Context, directory string) error {
	_, file, _, _ := goruntime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "../../..")
	runGo := func(module string, args ...string) error {
		command := exec.CommandContext(ctx, "go", args...)
		command.Dir = module
		command.Stdout, command.Stderr = os.Stdout, os.Stderr
		return command.Run()
	}
	if err := runGo(filepath.Join(root, "runtime"), "build", "-mod=readonly", "-trimpath", "-ldflags=-s -w", "-o", directory,
		"./testdata/"+fixturePluginName, "./internal/bootstrap/testdata/"+probeName,
		"./internal/bootstrap/testdata/call-contributor", "./internal/bootstrap/testdata/stream-query"); err != nil {
		return err
	}
	if err := runGo(filepath.Join(root, "apps", "cli"), "build", "-mod=readonly", "-o", filepath.Join(directory, "flame"), "."); err != nil {
		return err
	}

	reviews := filepath.Join(root, "examples", "plugins", "reviews")
	backend := filepath.Join(reviews, "backend")
	for _, project := range []struct{ path, executable string }{{".", "reviews"}, {"analyzer", "review-analyzer"}} {
		destination := filepath.Join(directory, project.executable)
		if err := copyProjectPackage(ctx, filepath.Join(reviews, project.path), destination); err != nil {
			return err
		}
		binary := filepath.Join(destination, "bin", project.executable)
		if err := runGo(backend, "build", "-mod=readonly", "-trimpath", "-ldflags=-s -w", "-o", binary, "./cmd/"+project.executable); err != nil {
			return err
		}
	}
	return runGo(backend, "test", "-mod=readonly", "-c", "-o", filepath.Join(directory, "reviews-backend.test"), "./cmd/reviews")
}

func copyProjectPackage(ctx context.Context, project, destination string) error {
	if err := os.CopyFS(destination, os.DirFS(filepath.Join(project, "package"))); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(project, "component", "component.tsx")); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	_, file, _, _ := goruntime.Caller(0)
	builder := filepath.Join(filepath.Dir(file), "../../../tooling/plugins/build-components.mjs")
	command := exec.CommandContext(ctx, "node", builder, "--project", project, "--resources", destination)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("compile %s component: %w\n%s", project, err, output)
	}
	return nil
}

func buildNodeFixture(t *testing.T, entry, directory string) {
	t.Helper()
	const fixtures = "../testsupport/testdata"
	build := exec.CommandContext(t.Context(), "node", filepath.Join(fixtures, "build-backend.mjs"), filepath.Join(fixtures, entry), directory)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %s: %v", entry, output, err)
	}
}

// packageWithBackendFixture is the package of a first-party plugin whose Node
// backend was built from another entry.
func packageWithBackendFixture(t *testing.T, plugin, entry string) string {
	t.Helper()
	source := filepath.Join(t.TempDir(), plugin)
	if err := os.CopyFS(source, os.DirFS(filepath.Join(firstPartyPackages, plugin))); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(source, "backend")); err != nil {
		t.Fatal(err)
	}
	buildNodeFixture(t, entry, filepath.Join(source, "backend"))
	authorPluginPackage(t, source)
	return source
}

const (
	testManifestPath    = "plugin.json"
	testDeclarationPath = "io.github.tangerg.flame/declaration.json"
)

type valueInput struct {
	Value string `json:"value"`
}

// valueTool is a read-only Tool of an installed backend that answers its value
// argument.
func valueTool(name string, answer func(string) string) pluginsdk.Tool {
	return testsupport.Must(pluginsdk.NewQueryTool(pluginsdk.ToolConfig{Name: name, Title: name, Description: "Fixture tool " + name},
		func(_ context.Context, input valueInput) (string, error) { return answer(input.Value), nil }))
}

// serveTestBackend serves unit from the test process and returns the backend a
// package declares for it.
func serveTestBackend(t *testing.T, unit backend.Unit) fixtureBackend {
	t.Helper()
	return relayBackend(listenTestBackend(t, func(ctx context.Context, connection net.Conn) {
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

// relayBackend is a backend whose process relays the real wire to a unit served
// at address, so a test can hold the unit in process.
func relayBackend(address string) fixtureBackend {
	return fixtureBackend{Runtime: "native", Entry: fixturePluginEntry, Args: []string{"proxy", address}}
}

// testPackage returns the files of a package whose Flame declaration holds
// fields, such as backend and contributions.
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
	Runtime  string   `json:"runtime"`
	Entry    string   `json:"entry"`
	Args     []string `json:"args,omitempty"`
	OnDemand bool     `json:"onDemand,omitzero"`
}

func declaredBackend(t *testing.T, declaration map[string]jsontext.Value) fixtureBackend {
	t.Helper()
	var declared fixtureBackend
	if data, ok := declaration["backend"]; ok {
		if err := json.Unmarshal(data, &declared); err != nil {
			t.Fatal(err)
		}
	}
	return declared
}

// instrumentBackend puts a fixture of the test distribution in front of the
// native program that the package at source declares.
func instrumentBackend(t *testing.T, source string, redirect func(entry string) fixtureBackend) {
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
	original := declaredBackend(t, declaration)
	if original.Runtime != "native" || len(original.Args) != 0 {
		t.Fatalf("expected a native backend without arguments in %s", path)
	}
	redirected := redirect(original.Entry)
	redirected.OnDemand = original.OnDemand
	declaration["backend"], err = json.Marshal(redirected)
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
	instrumentBackend(t, source, func(entry string) fixtureBackend {
		return fixtureBackend{Runtime: "native", Entry: "bin/" + probeName, Args: []string{evidence, "./" + entry, fault.method, fault.tool, fault.mode}}
	})
	return evidence
}

func withheldResult[T any](t *testing.T, evidence string) T {
	t.Helper()
	raw, err := os.ReadFile(evidence)
	if err != nil {
		t.Fatalf("backend did not reply before transport loss: %v", err)
	}
	var captured struct {
		Response struct {
			Result *T `json:"result"`
		} `json:"response"`
	}
	if err := json.Unmarshal(raw, &captured); err != nil {
		t.Fatal(err)
	}
	if captured.Response.Result == nil {
		t.Fatal("withheld response contained no result")
	}
	return *captured.Response.Result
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
	if entry := declaredBackend(t, declaration).Entry; entry == fixturePluginEntry || entry == "bin/"+probeName {
		name := filepath.Base(entry)
		binary, err := os.ReadFile(fixturePath(name))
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
	release, err := pluginpackage.BuildRelease(t.Context(), source, plugin.Target{OS: goruntime.GOOS, Arch: goruntime.GOARCH}, io.Discard, delivery.Contract().HasUnaryQuery)
	if err != nil {
		t.Fatalf("author plugin release: %v", err)
	}
	return release.Digest()
}

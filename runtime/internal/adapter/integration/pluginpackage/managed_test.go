package pluginpackage

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"
)

func TestMain(tests *testing.M) { os.Exit(disttest.Run(tests, testsupport.PrepareNode)) }

func TestManagedNodeFixturePreservesExistingRuntimes(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	testBinary := filepath.Join(directory, filepath.Base(executable))
	if err := os.WriteFile(testBinary, program, 0700); err != nil {
		t.Fatal(err)
	}
	runtimes := filepath.Join(directory, "runtimes")
	if err := os.Mkdir(runtimes, 0700); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(runtimes, "existing")
	if err := os.WriteFile(original, []byte("installed runtime"), 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), testBinary, "-test.run=^$")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("run the compiled suite: %v\n%s", err, output)
	}
	if data, err := os.ReadFile(original); err != nil || string(data) != "installed runtime" {
		t.Fatalf("existing runtime after the suite: %q, %v", data, err)
	}
}

func managedFiles(managed string) map[string]string {
	return map[string]string{
		"plugin.json":                          `{"$schema":"` + packagefile.ManifestSchema + `","name":"test.managed","extensions":{"` + plugin.Namespace + `":{"declaration":"` + plugin.Namespace + `/declaration.json"}}}`,
		plugin.Namespace + "/declaration.json": `{"protocol":"` + plugincontract.Protocol + `","managedBackends":` + managed + `}`,
		"backend/start.mjs":                    `const value = await import("./lazy.mjs"); process.stdout.write(value.default);`,
		"backend/lazy.mjs":                     `export default "original";`,
	}
}

func TestManagedBackendLeasesCompleteGraphAndIgnoresAmbientNode(t *testing.T) {
	r := testReleases(t)
	source := writePackage(t, managedFiles(`[{"id":"backend","runtime":"node","entry":"backend/start.mjs"}]`))
	release, err := materializePackage(t.Context(), r, source)
	if err != nil {
		t.Fatal(err)
	}
	installation, err := plugin.New(testsupport.InstallationID(t), plugins.DistributionSource(release.Name(), release.Digest()), release)
	if err != nil {
		t.Fatal(err)
	}
	if installation, err = installation.Enable(release); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NODE_OPTIONS", "--import=/missing/ambient.mjs")
	t.Setenv("NODE_PATH", "/missing/modules")
	program, err := r.Program(t.Context(), installation, release, testsupport.ServerName("backend"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := program.ReleaseContent(); err != nil {
			t.Error(err)
		}
	}()
	if err := os.WriteFile(filepath.Join(source, "backend/lazy.mjs"), []byte(`export default "changed";`), 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), program.Command, program.Args...)
	command.Dir, command.Env = program.Directory, program.Env
	output, err := command.CombinedOutput()
	if err != nil || string(output) != "original" {
		t.Fatalf("leased managed graph: %s, %v", output, err)
	}
	server, found, err := r.Server(t.Context(), installation, release, testsupport.ServerName("backend"), plugins.Declared)
	if err != nil || !found {
		t.Fatalf("server descriptor: found=%t, %v", found, err)
	}
	if process, ok := server.Connection.(mcpserver.StdioConnection); !ok || process.ExecutionEnvironment == "" {
		t.Fatal("activation lost its execution environment identity")
	}
}

func TestMissingManagedCompanionKeepsNativeActivationAndManagementUsable(t *testing.T) {
	node, err := testsupport.CurrentDistribution(t).Node()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(node.Command(), node.Command()+".unavailable"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Rename(node.Command()+".unavailable", node.Command()); err != nil {
			t.Error(err)
		}
	})
	files := managedFiles(`[{"id":"backend","runtime":"node","entry":"backend/start.mjs"},{"id":"native","runtime":"native","entry":"bin/native"}]`)
	files["bin/native"] = "fixture"
	r := testReleases(t)
	source := writePackage(t, files)
	if err := os.Chmod(filepath.Join(source, "bin/native"), 0700); err != nil {
		t.Fatal(err)
	}
	release, err := materializePackage(t.Context(), r, source)
	if err != nil {
		t.Fatal(err)
	}
	installation, err := plugin.New(testsupport.InstallationID(t), plugins.DistributionSource(release.Name(), release.Digest()), release)
	if err != nil {
		t.Fatal(err)
	}
	if installation, err = installation.Enable(release); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Program(t.Context(), installation, release, testsupport.ServerName("backend")); !errors.Is(err, plugin.ErrUnavailable) {
		t.Fatalf("missing companion was not isolated as unavailable: %v", err)
	}
	native, err := r.Program(t.Context(), installation, release, testsupport.ServerName("native"))
	if err != nil {
		t.Fatalf("missing Node withdrew native activation: %v", err)
	}
	if err := native.ReleaseContent(); err != nil {
		t.Fatal(err)
	}
	state, err := r.Realize(t.Context(), installation, release)
	if err != nil || len(state.UnavailableBackends) != 1 || state.UnavailableBackends[0] != testsupport.ServerName("backend") {
		t.Fatalf("management lost independent realization: %+v: %v", state, err)
	}
}

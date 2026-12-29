package pluginpackage

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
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
	if err := os.WriteFile(testBinary, program, 0o700); err != nil {
		t.Fatal(err)
	}
	runtimes := filepath.Join(directory, "runtimes")
	if err := os.Mkdir(runtimes, 0o700); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(runtimes, "existing")
	if err := os.WriteFile(original, []byte("installed runtime"), 0o600); err != nil {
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

func managedFiles(backend string) map[string]string {
	return map[string]string{
		"plugin.json":                          `{"$schema":"` + packagefile.ManifestSchema + `","name":"test.managed","extensions":{"` + plugin.Namespace + `":{"declaration":"` + plugin.Namespace + `/declaration.json"}}}`,
		plugin.Namespace + "/declaration.json": `{"protocol":"` + plugincontract.Protocol + `","backend":` + backend + `}`,
		"backend/start.mjs":                    `const value = await import("./lazy.mjs"); process.stdout.write(value.default);`,
		"backend/lazy.mjs":                     `export default "original";`,
	}
}

func TestManagedBackendLeasesCompleteGraphAndIgnoresAmbientNode(t *testing.T) {
	r := testReleases(t)
	source := writePackage(t, managedFiles(`{"runtime":"node","entry":"backend/start.mjs"}`))
	installation, release := installPackage(t, r, source)
	t.Setenv("NODE_OPTIONS", "--import=/missing/ambient.mjs")
	t.Setenv("NODE_PATH", "/missing/modules")
	program, err := r.Program(t.Context(), installation, release)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := program.ReleaseContent(); err != nil {
			t.Error(err)
		}
	}()
	if err := os.WriteFile(filepath.Join(source, "backend/lazy.mjs"), []byte(`export default "changed";`), 0o600); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), program.Command, program.Args...)
	command.Dir, command.Env = program.Directory, program.Env
	output, err := command.CombinedOutput()
	if err != nil || string(output) != "original" {
		t.Fatalf("leased managed graph: %s, %v", output, err)
	}
}

func installPackage(t *testing.T, r *Releases, source string) (plugin.Installation, plugin.Release) {
	t.Helper()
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
	return installation, release
}

func TestMissingNodeWithholdsOnlyThePluginsThatNeedIt(t *testing.T) {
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
	r := testReleases(t)
	installation, release := installPackage(t, r, writePackage(t, managedFiles(`{"runtime":"node","entry":"backend/start.mjs"}`)))
	if _, err := r.Program(t.Context(), installation, release); !errors.Is(err, plugin.ErrUnavailable) {
		t.Fatalf("a backend without its interpreter: %v", err)
	}
	if state, err := r.Realize(t.Context(), release); err != nil || state != plugins.RealizationUnsupported {
		t.Fatalf("a plugin that needs the missing interpreter is %q: %v", state, err)
	}
	files := managedFiles(`{"runtime":"native","entry":"bin/native"}`)
	files["bin/native"] = "fixture"
	source := writePackage(t, files)
	if err := os.Chmod(filepath.Join(source, "bin/native"), 0o700); err != nil {
		t.Fatal(err)
	}
	installation, release = installPackage(t, r, source)
	native, err := r.Program(t.Context(), installation, release)
	if err != nil {
		t.Fatalf("missing Node withdrew a native backend: %v", err)
	}
	if err := native.ReleaseContent(); err != nil {
		t.Fatal(err)
	}
	if state, err := r.Realize(t.Context(), release); err != nil || state != plugins.RealizationAvailable {
		t.Fatalf("a native plugin without the interpreter is %q: %v", state, err)
	}
}

package pluginpackage

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/frame/sdk/go/distribution"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func writePackage(t *testing.T, files map[string]string) string {
	t.Helper()
	directory := t.TempDir()
	for name, body := range files {
		if name == "plugin.json" {
			body = versionedManifest(body)
		}
		writeFixtureFile(t, directory, name, []byte(body))
	}
	markServerCommandsExecutable(t, directory, files)
	for name, body := range files {
		if strings.HasSuffix(name, "declaration.json") {
			writeComponentGraphs(t, directory, files, body)
		}
	}
	return directory
}

// versionedManifest gives a fixture manifest the version every release requires
// unless the fixture states its own.
func versionedManifest(body string) string {
	var object map[string]jsontext.Value
	if json.Unmarshal([]byte(body), &object) != nil || object == nil {
		return body
	}
	if _, exists := object["version"]; exists {
		return body
	}
	object["version"] = jsontext.Value(`"1.0.0"`)
	encoded, _ := json.Marshal(object)
	return string(encoded)
}

func writeFixtureFile(t *testing.T, directory, name string, body []byte) {
	t.Helper()
	destination := filepath.Join(directory, name)
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, body, 0600); err != nil {
		t.Fatal(err)
	}
}

func markServerCommandsExecutable(t *testing.T, directory string, files map[string]string) {
	t.Helper()
	var declaration struct {
		Backends []struct {
			Command string `json:"command"`
		} `json:"managedBackends"`
	}
	if json.Unmarshal([]byte(files[plugin.Namespace+"/declaration.json"]), &declaration) != nil {
		return
	}
	for _, backend := range declaration.Backends {
		command, ok := strings.CutPrefix(backend.Command, "./")
		if !ok || !plugin.ValidResourcePath(command) {
			continue
		}
		if _, exists := files[command]; !exists {
			continue
		}
		if err := os.Chmod(filepath.Join(directory, command), 0700); err != nil {
			t.Fatal(err)
		}
	}
}

// writeComponentGraphs synthesizes the single-module graph each declared
// component entry needs, unless the fixture supplies that graph itself.
func writeComponentGraphs(t *testing.T, directory string, files map[string]string, declarationBody string) {
	t.Helper()
	var declaration struct {
		Components []struct {
			Entry  string `json:"entry"`
			Export string `json:"export"`
		} `json:"components"`
	}
	if json.Unmarshal([]byte(declarationBody), &declaration) != nil {
		return
	}
	graphs := map[string]*moduleGraph{}
	for _, component := range declaration.Components {
		if !plugin.ValidResourcePath(component.Entry) || component.Export == "" {
			continue
		}
		graphPath := path.Join(path.Dir(component.Entry), moduleGraphFilename)
		graph := graphs[graphPath]
		if graph == nil {
			graph = &moduleGraph{
				SchemaVersion: moduleGraphSchemaVersion, RuntimeProfile: hostModuleProfile, Entry: path.Base(component.Entry),
				Modules:          []moduleEntry{{Path: path.Base(component.Entry), Imports: []string{}, DynamicImports: []string{}, Exports: []string{}}},
				SharedSpecifiers: []string{},
			}
			graphs[graphPath] = graph
		}
		graph.Modules[0].Exports = append(graph.Modules[0].Exports, component.Export)
	}
	for name, graph := range graphs {
		if _, exists := files[name]; exists {
			continue
		}
		encoded, _ := json.Marshal(graph)
		writeFixtureFile(t, directory, name, encoded)
	}
}

func materializePackage(ctx context.Context, releases *Releases, source string) (plugin.Release, error) {
	info, err := os.Stat(source)
	if err != nil {
		return plugin.Release{}, err
	}
	if info.IsDir() {
		if _, err := BuildRelease(ctx, source, BuildTarget{OS: runtime.GOOS, Arch: runtime.GOARCH}, io.Discard, delivery.Contract().HasUnaryQuery); err != nil {
			return plugin.Release{}, err
		}
	}
	candidate, err := releases.Materialize(ctx, source)
	if err != nil {
		return plugin.Release{}, err
	}
	return candidate.Release(), candidate.Close()
}

func testReleases(t *testing.T) *Releases {
	t.Helper()
	directory := disttest.TempDirectory(t)
	db, err := persistence.Open(t.Context(), persistence.Config{
		DataDirectory: filepath.Join(directory, "runtime"), ValidateDirectory: persistencefixture.UnleasedDirectory,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	content, err := distribution.Open(distribution.Config{
		Directory: filepath.Join(directory, "releases"),
		Admission: db.Admission,
		Trust:     func(context.Context, distribution.Source, distribution.Release) error { return nil },
		Retained:  func(context.Context, framevalue.Digest) (bool, error) { return false, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := content.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	releases, err := New(content, filepath.Join(directory, "data"), db.PluginReleases, testsupport.CurrentDistribution(t), delivery.Contract().HasUnaryQuery)
	if err != nil {
		t.Fatal(err)
	}
	return releases
}

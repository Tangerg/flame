package pluginpackage

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	"github.com/Tangerg/frame/runtime/distribution"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// moduleGraph is what the component compiler wrote about the modules beside it.
type moduleGraph struct {
	SchemaVersion    int           `json:"schemaVersion"`
	RuntimeProfile   string        `json:"runtimeProfile"`
	Entry            string        `json:"entry"`
	Modules          []moduleEntry `json:"modules"`
	SharedSpecifiers []string      `json:"sharedSpecifiers"`
}
type moduleEntry struct {
	Path           string   `json:"path"`
	Imports        []string `json:"imports"`
	DynamicImports []string `json:"dynamicImports"`
	Exports        []string `json:"exports"`
}

func readModules(ctx context.Context, files packageFiles, components []plugin.ClientComponent) (map[plugin.ContributionID]plugin.ComponentModule, error) {
	modules := make(map[plugin.ContributionID]plugin.ComponentModule, len(components))
	for _, component := range components {
		module, err := readModule(ctx, files, component)
		if err != nil {
			return nil, fmt.Errorf("component %q: %w", component.ID, err)
		}
		modules[component.ID] = module
	}
	return modules, nil
}

func readModule(ctx context.Context, files packageFiles, component plugin.ClientComponent) (plugin.ComponentModule, error) {
	directory := path.Dir(component.Entry)
	name := path.Join(directory, moduleGraphFilename)
	encoded, err := files.read(ctx, name, maxManifestBytes)
	if err != nil {
		return plugin.ComponentModule{}, err
	}
	graph, err := decodeModuleGraph(encoded, name)
	if err != nil {
		return plugin.ComponentModule{}, err
	}
	if err := graph.validate(component); err != nil {
		return plugin.ComponentModule{}, fmt.Errorf("%s: %w", name, err)
	}
	module := plugin.ComponentModule{Profile: graph.RuntimeProfile, Paths: []string{component.Entry}, Shared: graph.SharedSpecifiers}
	for _, item := range graph.Modules {
		if item.Path != graph.Entry {
			module.Paths = append(module.Paths, path.Join(directory, item.Path))
		}
	}
	return module, nil
}

func decodeModuleGraph(encoded []byte, name string) (moduleGraph, error) {
	// Another version can differ in everything but this member.
	var version struct {
		SchemaVersion int `json:"schemaVersion"`
	}
	if err := json.Unmarshal(encoded, &version); err != nil {
		return moduleGraph{}, fmt.Errorf("%s: %w", name, err)
	}
	if version.SchemaVersion != moduleGraphSchemaVersion {
		return moduleGraph{}, fmt.Errorf("%s has the schema version %d, so the component requires rebuilding for %d", name, version.SchemaVersion, moduleGraphSchemaVersion)
	}
	var graph moduleGraph
	return graph, framevalue.DecodeValue(encoded, &graph, name)
}

func (g moduleGraph) validate(component plugin.ClientComponent) error {
	if g.Entry != path.Base(component.Entry) {
		return fmt.Errorf("its entry is %q, not %q", g.Entry, path.Base(component.Entry))
	}
	modules := make(map[string]moduleEntry, len(g.Modules))
	for _, module := range g.Modules {
		if !plugin.ValidResourcePath(module.Path) {
			return fmt.Errorf("the module %q has no portable path", module.Path)
		}
		if _, duplicate := modules[module.Path]; duplicate {
			return fmt.Errorf("the module %q is listed twice", module.Path)
		}
		modules[module.Path] = module
	}
	if entry := modules[g.Entry]; !slices.Contains(entry.Exports, component.Export) {
		return fmt.Errorf("the entry does not export %q", component.Export)
	}
	imported := make(map[string]bool)
	for _, module := range g.Modules {
		for _, dependency := range slices.Concat(module.Imports, module.DynamicImports) {
			if _, own := modules[dependency]; !own {
				imported[dependency] = true
			}
		}
	}
	shared := make(map[string]bool, len(g.SharedSpecifiers))
	for _, name := range g.SharedSpecifiers {
		shared[name] = true
	}
	if len(shared) != len(g.SharedSpecifiers) || !maps.Equal(imported, shared) {
		return fmt.Errorf("the shared modules %q are not the ones that the modules import", g.SharedSpecifiers)
	}
	return nil
}

// frameModule describes the program of a component to Frame, if this host has
// the modules that it was built for.
func frameModule(module plugin.ComponentModule) (*distribution.Module, error) {
	if module.Profile != hostModuleProfile {
		return nil, fmt.Errorf("the component was built for %q and requires rebuilding for %q", module.Profile, hostModuleProfile)
	}
	entry, own := module.Paths[0], module.Paths[1:]
	directory := path.Dir(entry) + "/"
	result := &distribution.Module{Entry: entry, Imports: []distribution.ModuleImport{}}
	for _, name := range own {
		result.Imports = append(result.Imports, distribution.ModuleImport{Specifier: "./" + strings.TrimPrefix(name, directory), Path: name})
	}
	for _, name := range module.Shared {
		if !slices.Contains(hostModuleSpecifiers[:], name) {
			return nil, fmt.Errorf("the host has no module %q", name)
		}
		result.Imports = append(result.Imports, distribution.ModuleImport{Specifier: name, Shared: &distribution.HostModuleReference{Profile: module.Profile}})
	}
	slices.SortFunc(result.Imports, func(a, b distribution.ModuleImport) int { return strings.Compare(a.Specifier, b.Specifier) })
	return result, nil
}

package extensions

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/plugin/packagefile"
)

const HostNamespace = "terminal"

type Plugin struct {
	ID       string
	Version  string
	Source   string
	Requires []string
	Commands []SlashCommand
}

func validateManifest(plugin Plugin) error {
	id := plugin.ID
	if !packagefile.ValidName(id) || id == HostNamespace || strings.HasPrefix(id, HostNamespace+".") {
		return fmt.Errorf("extensions: invalid local package name %q", id)
	}
	return validateDependencies(id, plugin.Requires)
}

func validateDependencies(pluginID string, dependencies []string) error {
	seen := make(map[string]struct{}, len(dependencies))
	for _, dependency := range dependencies {
		switch {
		case !packagefile.ValidName(dependency):
			return fmt.Errorf("extensions: plugin %q has invalid dependency %q", pluginID, dependency)
		case dependency == pluginID:
			return fmt.Errorf("extensions: plugin %q depends on itself", pluginID)
		}
		if _, duplicate := seen[dependency]; duplicate {
			return fmt.Errorf("extensions: plugin %q repeats dependency %q", pluginID, dependency)
		}
		seen[dependency] = struct{}{}
	}
	return nil
}

func clonePlugin(plugin Plugin) Plugin {
	plugin.Requires = slices.Clone(plugin.Requires)
	plugin.Commands = slices.Clone(plugin.Commands)
	for i := range plugin.Commands {
		plugin.Commands[i].Descriptor.Aliases = slices.Clone(plugin.Commands[i].Descriptor.Aliases)
	}
	return plugin
}

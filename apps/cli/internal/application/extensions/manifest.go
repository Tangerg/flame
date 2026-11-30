package extensions

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/plugin/packagefile"
)

func ValidateManifest(plugin Plugin) error {
	id := plugin.ID
	if !packagefile.ValidName(id) || ReservedPluginID(id) {
		return fmt.Errorf("extensions: invalid local package name %q", id)
	}
	if plugin.Setup == nil {
		return fmt.Errorf("extensions: plugin %q has no setup", id)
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
	plugin.ID = strings.Clone(plugin.ID)
	plugin.Version = strings.Clone(plugin.Version)
	plugin.Requires = slices.Clone(plugin.Requires)
	return plugin
}

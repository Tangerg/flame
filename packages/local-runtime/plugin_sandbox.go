package localruntime

import "path/filepath"

func (d Distribution) PluginSandboxExecutable() string {
	return filepath.Join(d.directory, "flame-plugin-sandbox")
}

package pluginpackage

import (
	"errors"
	"os"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	pluginprocess "github.com/Tangerg/flame/sdk/go/plugin/process"
	"github.com/Tangerg/flame/sdk/go/sandbox"
	"github.com/Tangerg/frame/runtime/managed"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (r *Releases) isolatedProgram(process mcpserver.StdioConnection, release, data string) (managed.Program, error) {
	arguments, err := sandbox.IsolatedPluginArguments(process.Command, release, data, process.Args)
	if err != nil {
		return managed.Program{}, errors.Join(plugin.ErrUnavailable, err)
	}
	launcher := r.deployment.PluginSandboxExecutable()
	executable, err := os.ReadFile(launcher)
	if err != nil {
		return managed.Program{}, errors.Join(plugin.ErrUnavailable, err)
	}
	return managed.Program{
		Command: launcher, ExecutableDigest: framevalue.Hash(executable),
		Args: arguments, Directory: data,
		Env: []string{pluginprocess.DataVariable + "=" + data, pluginprocess.RootVariable + "=" + release, "HOME=" + data, "TMPDIR=" + data},
	}, nil
}

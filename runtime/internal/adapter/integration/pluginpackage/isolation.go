package pluginpackage

import (
	"errors"
	"os"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/sandbox"
	"github.com/Tangerg/frame/runtime/managed"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (r *Releases) isolatedProgram(command string, args []string, release plugin.Release, directory, data string) (managed.Program, error) {
	arguments, err := sandbox.IsolatedPluginArguments(command, directory, data, args)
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
		Env: append(placement(release, directory, data), "HOME="+data, "TMPDIR="+data),
	}, nil
}

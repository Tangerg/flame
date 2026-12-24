package pluginpackage

import (
	"context"
	"errors"
	"os"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	pluginprocess "github.com/Tangerg/flame/sdk/go/plugin/process"
	"github.com/Tangerg/flame/sdk/go/sandbox"
	"github.com/Tangerg/frame/runtime/managed"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (r *Releases) isolatedProgram(ctx context.Context, declared plugin.Server, process mcpserver.StdioConnection, release, data string) (managed.Program, error) {
	if declared.Runtime == plugin.Node {
		node, err := r.node()
		if err != nil {
			return managed.Program{}, err
		}
		// The runner compares the launcher it starts, not the interpreter that one executes.
		if err := node.Verify(ctx); err != nil {
			return managed.Program{}, errors.Join(plugin.ErrUnavailable, err)
		}
	}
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

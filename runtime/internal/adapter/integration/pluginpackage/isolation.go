package pluginpackage

import (
	"errors"
	"os"

	pluginprocess "github.com/Tangerg/flame/packages/go-sdk/plugin/process"
	"github.com/Tangerg/flame/packages/go-sdk/sandbox"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func (r *Releases) isolatedPluginLaunch(process mcpserver.StdioConnection, release, data string) (*mcpapp.Stdio, error) {
	arguments, err := sandbox.IsolatedPluginArguments(process.Command, release, data, process.Args)
	if err != nil {
		return nil, errors.Join(plugin.ErrUnavailable, err)
	}
	launcher := r.deployment.PluginSandboxExecutable()
	executable, err := os.ReadFile(launcher)
	if err != nil {
		return nil, errors.Join(plugin.ErrUnavailable, err)
	}
	return &mcpapp.Stdio{
		Command: launcher, ExpectedExecutable: framevalue.Hash(executable),
		Args: arguments, Dir: data,
		Env: map[string]string{
			pluginprocess.RootVariable: release, pluginprocess.DataVariable: data, "HOME": data, "TMPDIR": data,
		},
	}, nil
}

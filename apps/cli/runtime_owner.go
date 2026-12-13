package main

import (
	"context"
	"os"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/cmd"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/terminal"
)

func newRuntimeOwnerAt(flameHome string) *runtimebinding.Owner {
	return runtimebinding.NewOwner(runtimebinding.Config{
		ProductRoot: flameHome, ClientVersion: cmd.Version(),
		RemoteToken: os.Getenv("FLAME_RUNTIME_TOKEN"),
	})
}

func runtimeDependencies(owner *runtimebinding.Owner, stateDirectory string) cmd.Dependencies {
	openWorkbench := workbenchFactory(stateDirectory)
	return cmd.Dependencies{
		OpenRuntime: func(ctx context.Context, target settings.Runtime) (cmd.Runtime, error) {
			return owner.Connection(ctx, target)
		},
		StartTerminal: func(ctx context.Context, request cmd.TerminalRequest) error {
			return terminal.RunOnTerminal(ctx, request.Settings.UI.Mouse, func(ctx context.Context) (terminal.Config, error) {
				connection, err := owner.Connection(ctx, request.Settings.Runtime)
				if err != nil {
					return terminal.Config{}, err
				}
				return terminalConfig(connection, request, openWorkbench), nil
			})
		},
		OpenWorkbench: openWorkbench,
	}
}

func terminalConfig(connection *runtimebinding.Connection, request cmd.TerminalRequest, openWorkbench func(settings.Runtime, string) (*workbench.Store, error)) terminal.Config {
	configured := request.Settings.Clone()
	return terminal.Config{
		Runtime:       connection,
		Dashboard:     request.Dashboard,
		ClientVersion: cmd.Version(), SessionID: request.SessionID, Workspace: request.Workspace,
		InitialPrompt: request.InitialPrompt, Settings: configured, LocalDirectory: request.LocalDirectory,
		OpenWorkbench: func() (*workbench.Store, error) {
			return openWorkbench(configured.Runtime, connection.IdempotencyLimits().Namespace)
		},
	}
}

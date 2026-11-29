package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/adapter/sideload"
	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/cmd"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/terminal"
)

func newRuntimeOwnerAt(flameHome string) (*runtimebinding.Owner, error) {
	userHome, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve runtime home: %w", err)
	}
	return runtimebinding.NewOwner(runtimebinding.Config{
		ProductRoot: flameHome, UserHomePath: userHome,
		ConfigDirectories: runtimeConfigDirectories(), ClientVersion: cmd.Version(),
		RemoteToken: os.Getenv("FLAME_RUNTIME_TOKEN"),
	}), nil
}

func runtimeDependencies(owner *runtimebinding.Owner, stateDirectory string) cmd.Dependencies {
	openWorkbench := workbenchFactory(stateDirectory)
	return cmd.Dependencies{
		OpenRuntime: func(ctx context.Context, target settings.Runtime) (cmd.Runtime, cmd.RuntimeProfile, error) {
			connection, err := owner.Connection(ctx, target)
			if err != nil {
				return nil, nil, err
			}
			profile := connection.Profile()
			return connection, profile, nil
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
	profile := connection.Profile()
	configured := request.Settings.Clone()
	cfg := terminal.Config{
		Runtime: connection, RuntimeProfile: profile,
		Workspaces: connection, Changes: connection, Transfers: connection, Usage: connection, ModelConfig: connection,
		Goals: connection, Skills: connection, MCP: connection, Plugins: connection,
		DiagnosticTools:  connection.DiagnosticTools(),
		AuthoringContext: connection.AuthoringContext(), Hooks: connection.Hooks(),
		Feedback:      connection.Feedback(),
		ClientVersion: cmd.Version(), SessionID: request.SessionID, Workspace: request.Workspace,
		InitialPrompt: request.InitialPrompt, Settings: configured,
		PluginSources: []extensions.Source{sideload.New(configured.Plugins.Directories)},
		OpenWorkbench: func() (*workbench.Store, error) {
			return openWorkbench(configured.Runtime, profile.IdempotencyLimits().Namespace)
		},
	}
	if configured.Runtime.Mode == settings.RuntimeRemote {
		cfg.LocalDirectory = request.LocalDirectory
		cfg.DetachOnExit = true
	}
	return cfg
}

package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/adapter/workbenchdb"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/cmd"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/terminal"
)

func newRuntimeOwnerAt(flameHome string) *runtimebinding.Owner {
	return runtimebinding.NewOwner(runtimebinding.Config{
		ProductRoot:   flameHome,
		OpenWorkbench: workbenchdb.ForTargets(filepath.Join(flameHome, "cli")),
		RemoteToken:   os.Getenv(runtimebinding.TokenVariable),
	})
}

func runtimeDependencies(owner *runtimebinding.Owner) cmd.Dependencies {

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
				return terminalConfig(connection, request), nil
			})
		},
	}
}

func terminalConfig(connection *runtimebinding.Connection, request cmd.TerminalRequest) terminal.Config {
	configured := request.Settings.Clone()
	return terminal.Config{
		Runtime:       connection,
		Dashboard:     request.Dashboard,
		ClientVersion: cmd.Version(), SessionID: request.SessionID, Workspace: request.Workspace,
		InitialPrompt: request.InitialPrompt, Settings: configured,
		LocalDirectory: terminal.LocalDirectory{Path: request.LocalDirectory, Named: request.LocalDirectoryNamed},
		OpenWorkbench:  connection.CommandStore,
	}
}

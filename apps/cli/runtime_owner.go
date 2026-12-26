package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/localstate"
	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/cmd"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/terminal"
)

func newRuntimeOwnerAt(flameHome string) *runtimebinding.Owner {
	return runtimebinding.NewOwner(runtimebinding.Config{
		ProductRoot: flameHome,
		OpenJournal: localState(flameHome).OpenJournal,
		RemoteToken: os.Getenv(runtimebinding.TokenVariable),
	})
}

func localState(flameHome string) localstate.Root {
	return localstate.Root(filepath.Join(flameHome, "cli"))
}

func runtimeDependencies(owner *runtimebinding.Owner, flameHome string) cmd.Dependencies {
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
				return terminal.Config{
					Runtime:       connection,
					Dashboard:     request.Dashboard,
					ClientVersion: cmd.Version(), SessionID: request.SessionID, Workspace: request.Workspace,
					InitialPrompt: request.InitialPrompt, Settings: request.Settings.Clone(),
					LocalDirectory: terminal.LocalDirectory{Path: request.LocalDirectory, Named: request.LocalDirectoryNamed},
					OpenWorkbench: func() (*workbench.Store, error) {
						return localState(flameHome).OpenWorkbench(request.Settings.Runtime, connection.Discovery().Scope)
					},
				}, nil
			})
		},
	}
}

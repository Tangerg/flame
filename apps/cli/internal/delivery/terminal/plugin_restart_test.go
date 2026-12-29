package terminal

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTerminalRestartsAPluginWhoseProgramCannotRun(t *testing.T) {
	workspace := t.TempDir()
	service := startTerminalService(t, workspace, uncalledProvider(t))
	connection, session := connectTerminal(t, service.RemoteConfig, workspace)
	host := openSessionNavigationTerminal(t, connection, session)
	leave := func() {
		t.Helper()
		if !host.Press(input.Esc) {
			t.Fatal("terminal refused to close the page")
		}
		host.Shows(t, "Ask flame")
	}
	const tools, tool, fault = "/tools schedules", "schedules_create", "its program is not running"
	const restart = "/plugin-restart flame.schedules"
	schedules := terminalActionInstallation(t, connection, "flame.schedules")
	ready := func() {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		waitForTerminalState(t, ctx, "the program of schedules", func() (bool, error) {
			programs, err := connection.ListBackends(ctx)
			return slices.Contains(programs, protocol.BackendStatus{InstallationID: schedules.ID, State: protocol.BackendRunning}), err
		})
	}
	ready()
	invokeTerminalAction(t, host, tools)
	host.Shows(t, tool)

	target := protocol.SetPluginEnablementRequest{ReleaseID: schedules.Release.ReleaseID, Version: schedules.Version}
	disabled, err := connection.SetPluginEnablement(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}
	database := filepath.Join(service.Data.Path(), "plugins", "data", schedules.ID, "schedules.db")
	if err := os.Chmod(database, 0); err != nil {
		t.Fatal(err)
	}
	target.Version, target.Enabled = disabled.Version, true
	if _, err := connection.SetPluginEnablement(t.Context(), target); err != nil {
		t.Fatal(err)
	}
	host.Shows(t, fault)
	host.Shows(t, restart)
	leave()
	invokeTerminalAction(t, host, "/plugins")
	host.Shows(t, fault)
	host.Shows(t, restart)
	leave()

	if err := os.Chmod(database, 0o600); err != nil {
		t.Fatal(err)
	}
	invokeTerminalAction(t, host, restart)
	host.Shows(t, "is restarting")
	ready()
	invokeTerminalAction(t, host, tools)
	host.Shows(t, tool)
	host.Hides(t, fault)
}

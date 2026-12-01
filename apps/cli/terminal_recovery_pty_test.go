package main

import (
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestProductionTerminalOpensAnotherSessionWithAnExpiredRollback(t *testing.T) {
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
	binary := buildProductionBinary(t)
	environment := terminalTestEnvironment(t, map[string]string{
		"TERM": "xterm-256color", "FLAME_PROVIDER": "anthropic", "FLAME_MODEL": "claude-opus-5",
		"FLAME_APIKEY": "test-key", "FLAME_BASEURL": "http://127.0.0.1:1", "OTEL_SDK_DISABLED": "true",
		"XDG_CONFIG_HOME": t.TempDir(),
	})
	endpoint := runtimefixture.StartService(t, t.TempDir(), environment)
	environment = append(environment, "FLAME_CLI_RUNTIME_ENDPOINT="+endpoint)
	home := isolatedProductHome(t, environment, "")
	workspace := t.TempDir()
	openTerminal := func(arguments ...string) *ptytest.Session {
		t.Helper()
		flags := append([]string{"--mouse=false", "--notifications=false"}, arguments...)
		session, err := ptytest.Start(t.Context(), ptytest.Config{
			Size: ptytest.Size{Cols: 96, Rows: 28}, Env: environment,
		}, binary, flags...)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		waitForVisibleTerminalText(t, session, "Ask flame")
		return session
	}
	type sessionCatalog struct {
		Items []struct {
			ID        string `json:"id"`
			Workspace struct {
				Path string `json:"path"`
			} `json:"workspace"`
		} `json:"items"`
	}
	sessions := func() sessionCatalog {
		t.Helper()
		return decodeCommandJSON[sessionCatalog](t,
			runTestBinary(t, binary, environment, "sessions", "ls", "--json"), "session catalog")
	}
	quitInteractiveSession(t, openTerminal("--workspace", workspace))
	catalog := sessions()
	if len(catalog.Items) != 1 {
		t.Fatalf("sessions after opening the original = %+v", catalog.Items)
	}
	original := catalog.Items[0]
	profile := decodeCommandJSON[struct {
		Discovery protocol.DiscoverResponse `json:"discovery"`
	}](t, runTestBinary(t, binary, environment, "runtime", "info", "--json"), "runtime profile")
	namespace := profile.Discovery.Capabilities.Limits.Idempotency.Namespace
	openWorkbench := func() *workbench.Store {
		t.Helper()
		store, err := workbenchFactory(filepath.Join(home, "cli"))(
			settings.Runtime{Endpoint: endpoint}, namespace,
		)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := store.Close(); err != nil {
				t.Error(err)
			}
		})
		return store
	}
	stagedAt := time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)
	guard, err := authoring.NewProtectedGuard(namespace, stagedAt.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	pending := workbench.PendingSessionRollback{
		CommandID: mutation.NewCommandID(), SessionID: original.ID, Scope: protocol.RestoreHistory,
		ExpectedWorkspacePath: original.Workspace.Path, StagedAt: stagedAt, Replay: guard,
	}
	store := openWorkbench()
	if err := store.StageSessionRollback(pending); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	quitInteractiveSession(t, openTerminal("--workspace", workspace))
	catalog = sessions()
	if len(catalog.Items) != 2 || catalog.Items[0].ID == catalog.Items[1].ID {
		t.Fatalf("sessions after opening another one = %+v", catalog.Items)
	}
	selected := openTerminal("--session", original.ID)
	waitForVisibleTerminalText(t, selected, "rollback outcome is unknown")
	quitInteractiveSession(t, selected)

	retained, found := openWorkbench().PendingSessionRollback(original.ID)
	if !found || retained != pending {
		t.Fatalf("opening sessions changed the original rollback: %+v", retained)
	}
}

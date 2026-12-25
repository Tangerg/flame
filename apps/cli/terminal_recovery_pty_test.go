package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/workbenchdb"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestProductionTerminalOpensAnotherSessionWithAnExpiredRollback(t *testing.T) {
	requirePTY(t)
	binary := standaloneBinary(t)
	environment := terminalTestEnvironment(t, map[string]string{
		"TERM": "xterm-256color", "FLAME_PROVIDER": "anthropic", "FLAME_MODEL": "claude-opus-5",
		"FLAME_APIKEY": "test-key", "FLAME_BASEURL": "http://127.0.0.1:1", "OTEL_SDK_DISABLED": "true",
		"XDG_CONFIG_HOME": t.TempDir(),
	})
	remote := runtimefixture.StartService(t, t.TempDir(), environment)
	environment = append(environment, "FLAME_CLI_RUNTIME_ENDPOINT="+remote.Endpoint, "FLAME_RUNTIME_TOKEN="+remote.Token)
	home := isolatedProductHome(t, environment, "")
	workspace := t.TempDir()
	openTerminal := func(arguments ...string) *ptytest.Session {
		t.Helper()
		flags := append([]string{"--mouse=false", "--notifications=false"}, arguments...)
		session := launchTerminalPTY(t, ptytest.Size{Cols: 96, Rows: 28}, environment, flags...)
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
	profile := decodeCommandJSON[protocol.DiscoverResponse](t, runTestBinary(t, binary, environment, "runtime", "info", "--json"), "runtime profile")
	namespace := profile.Scope
	openWorkbench := func() *workbench.Store {
		t.Helper()
		store, err := workbenchdb.ForTargets(filepath.Join(home, "cli"))(
			settings.Runtime{Endpoint: remote.Endpoint}, namespace,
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
		CommandID: mutation.NewCommandID(), SessionID: original.ID, Scope: protocol.RollbackHistory,
		Preview: protocol.Preview{ID: "expired", Condition: "expired", ExpiresAt: stagedAt}, StagedAt: stagedAt, Replay: guard,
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
	waitForVisibleTerminalText(t, selected, "the rollback of this session is not confirmed")
	quitInteractiveSession(t, selected)

	retained, found := openWorkbench().PendingSessionRollback(original.ID)
	if !found || retained != pending {
		t.Fatalf("opening sessions changed the original rollback: %+v", retained)
	}
}

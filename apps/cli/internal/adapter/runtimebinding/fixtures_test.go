package runtimebinding

import (
	"context"
	"os"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/workbenchdb"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

func configureIntegrationRuntime(t *testing.T) {
	t.Helper()
	t.Setenv("FLAME_PROVIDER", "anthropic")
	t.Setenv("FLAME_MODEL", "claude-opus-5")
	t.Setenv("FLAME_APIKEY", "test-key")
}

func openIntegrationRuntime(t *testing.T, workspace string) *Connection {
	t.Helper()
	return connectTestRuntime(t, runtimefixture.StartService(t, workspace, os.Environ()))
}

func connectTestRuntime(t *testing.T, endpoint string) *Connection {
	t.Helper()
	owner := NewOwner(Config{ClientVersion: "test"})
	runtime, err := owner.Connection(t.Context(), settings.Runtime{Endpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Shutdown(context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
	return runtime
}

func testStartRequest(sessionID, text string) authoring.StartRun {
	return authoring.StartRun{
		RunStartParameters: authoring.RunStartParameters{SessionID: sessionID},
		Input:              []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: text}},
	}
}

func openTestWorkbench(t *testing.T, directory string) *workbench.Store {
	t.Helper()
	persistence, err := workbenchdb.Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	store, err := workbench.Open(persistence)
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

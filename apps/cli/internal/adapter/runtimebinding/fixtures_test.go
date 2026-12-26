package runtimebinding

import (
	"context"
	"os"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/workbenchdb"
	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func configureIntegrationRuntime(t *testing.T) {
	t.Helper()
	t.Setenv("FLAME_PROVIDER", "anthropic")
	t.Setenv("FLAME_MODEL", "claude-opus-5")
	t.Setenv("FLAME_APIKEY", "test-key")
}

func openIntegrationRuntime(t *testing.T, workspace string) *Connection {
	t.Helper()
	return connectTestRuntime(t, runtimefixture.StartService(t, workspace, os.Environ()).RemoteConfig)
}

func connectTestRuntime(t *testing.T, remote runtimeclient.RemoteConfig) *Connection {
	t.Helper()
	owner := NewOwner(Config{RemoteToken: remote.Token, OpenWorkbench: workbenchdb.ForTargets(t.TempDir())})
	runtime, err := owner.Connection(t.Context(), settings.Runtime{Endpoint: remote.Endpoint})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	return runtime
}

func testStartRequest(t *testing.T, connection *Connection, sessionID, text string) authoring.StartRun {
	t.Helper()
	target, err := connection.PrepareStart(t.Context(), authoring.RunStartParameters{SessionID: sessionID})
	if err != nil {
		t.Fatal(err)
	}
	return authoring.StartRun{CommandID: mutation.NewCommandID(), Target: target, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: text}}}
}

func awaitRunBoundary(t *testing.T, ctx context.Context, c *Connection, sessionID, runID string) conversation.SessionSnapshot {
	t.Helper()
	follower := runworkflow.Follow{Source: c, SessionID: sessionID, RootRunID: runID, Update: func(conversation.SessionUpdate) error { return nil }}
	snapshot, err := follower.UntilBoundary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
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

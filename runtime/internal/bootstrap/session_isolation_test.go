package bootstrap

import (
	"errors"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestSessionIsolationIsReachableThroughTheProtocol(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	ctx := t.Context()

	_, api, _ := openProtocolRuntime(t, newReplyStub("ok"))

	workspace := testWorkspace(t, api, testWorkspaceID(t, api, home))
	created, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: workspace.ID, Title: "isolation",
	}})
	if err != nil {
		t.Fatalf("sessions.create: %v", err)
	}
	if created.Isolated {
		t.Fatal("a fresh session already runs in a scratch copy")
	}

	isolate := true
	updated, err := api.command[*protocol.Session](ctx, "sessions.update", protocol.UpdateSessionRequest{
		SessionID: created.ID, Version: created.Version, Isolated: &isolate,
	})
	if !workspace.IsolationAvailable {
		if !errors.Is(err, protocol.ErrIsolationUnavailable) {
			t.Fatalf("isolating without a sandbox = %+v, %v, want isolation_unavailable", updated, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("sessions.update: %v", err)
	}
	if !updated.Isolated {
		t.Fatalf("updated session = %+v, want isolation on", updated)
	}

	reread, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: created.ID})
	if err != nil {
		t.Fatalf("sessions.get: %v", err)
	}
	if !reread.Isolated {
		t.Fatalf("re-read session = %+v, want isolation to be durable", reread)
	}

	release := false
	restored, err := api.command[*protocol.Session](ctx, "sessions.update", protocol.UpdateSessionRequest{
		SessionID: created.ID, Version: reread.Version, Isolated: &release,
	})
	if err != nil {
		t.Fatalf("sessions.update releasing isolation: %v", err)
	}
	if restored.Isolated {
		t.Fatalf("restored session = %+v, want isolation off", restored)
	}
}

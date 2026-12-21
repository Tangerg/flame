package bootstrap

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestSessionImportRetiresCheckpointsFromTheReplacedHistory(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed; file checkpoints require git")
	}
	t.Setenv("FLAME_HOME", t.TempDir())
	workspace := t.TempDir()
	if out, err := exec.Command("git", "-C", workspace, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	path := filepath.Join(workspace, "material.txt")
	if err := os.WriteFile(path, []byte("original checkpoint\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	model := newReplyStub("completed")
	first, api, _ := openProtocolRuntime(t, model)
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, workspace), Title: "original history",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "record boundary"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "checkpoint boundary")
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, api, _ := openProtocolRuntime(t, model)
	exported, err := api.exportArchive(ctx, session.ID)
	if err != nil || exported == nil {
		t.Fatalf("export = %+v, %v", exported, err)
	}
	rollback := reviewRollback(t, second.Endpoint(), session.ID, started.RunID, protocol.RollbackFiles)
	if _, err := callSessionRollback(ctx, second.Endpoint(), rollback, "restore-original-checkpoint"); err != nil {
		t.Fatalf("original checkpoint is unavailable before import: %v", err)
	}
	if err := os.WriteFile(path, []byte("current material\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	exported.Session.Title = "restored history"
	imported, err := restoreArchive(ctx, second.Endpoint(), *exported)
	if err != nil || imported.Session.Title != "restored history" {
		t.Fatalf("import = %+v, %v", imported, err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}

	third, _, _ := openProtocolRuntime(t, model)
	proposal := historyProposal(t, third.Endpoint(), session.ID, started.RunID, protocol.HistoryRollback)
	proposal.Scope = protocol.RollbackFiles
	if _, err := third.Endpoint().Call[protocol.HistoryProposal, *protocol.HistoryPreview](ctx, "history.preview", proposal, protocol.CommandOptions{}); !errors.Is(err, protocol.ErrBoundaryInvalid) {
		t.Fatalf("restored history reused its predecessor's file checkpoint: %v", err)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "current material\n" {
		t.Fatalf("workspace content after refused rollback = %q, %v", content, err)
	}
}

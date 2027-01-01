package bootstrap

import (
	json "encoding/json/v2"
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

func TestSessionHistoryKeepsAdmissionOrderWhenTheClockMovesBack(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	host, api, _ := openProtocolRuntime(t, newReplyStub("answer"))
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
	if err != nil {
		t.Fatal(err)
	}
	start := func(text string) string {
		t.Helper()
		opened, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: text}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitBoundary(t, events, text)
		return opened.RunID
	}
	first, last := start("keep this turn"), start("remove this turn")
	original, err := api.exportArchive(ctx, session.ID)
	if err != nil || len(original.Runs) != 2 {
		t.Fatalf("capture both turns: %v", err)
	}
	// The archive records two turns in order even if their wall clock readings go backwards.
	original.Runs[1].StartedAt = original.Runs[0].StartedAt.Add(-1)
	if _, err := restoreArchive(ctx, host.Endpoint(), *original); err != nil {
		t.Fatal(err)
	}
	client := connectRuntimeHTTP(t, host, 1<<20)
	snapshot, err := client.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: session.ID, ItemLimit: new(2)})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Items.NextCursor == "" {
		t.Fatal("missing the earlier page")
	}
	earlier, err := client.ListItems(ctx, protocol.ListItemsRequest{SessionKey: snapshot.Info.Key(), Order: protocol.ItemOrderDesc, PageQuery: protocol.PageQuery{Cursor: snapshot.Items.NextCursor}})
	if err != nil {
		t.Fatal(err)
	}
	snapshot = new(snapshot.Extend(*earlier))
	if snapshot.Info.LastRootID() != last || len(snapshot.Items.Runs) != 2 || snapshot.Items.Runs[0].ID != first || snapshot.Items.Runs[1].ID != last {
		t.Errorf("last root %q, want %q with first root %q", snapshot.Info.LastRootID(), last, first)
	}
	list := protocol.ListRunsRequest{SessionID: session.ID, HistoryID: snapshot.Info.HistoryID, PageQuery: protocol.PageQuery{Limit: new(1)}}
	page, err := client.ListRuns(ctx, list)
	if err != nil || len(page.Data) != 1 || page.NextCursor == "" {
		t.Fatalf("first page: %v", err)
	}
	if page.Data[0].ID != last {
		t.Errorf("newest Run %q, want %q", page.Data[0].ID, last)
	}
	list.Cursor = page.NextCursor
	page, err = client.ListRuns(ctx, list)
	if err != nil || len(page.Data) != 1 || page.NextCursor != "" || page.Data[0].ID != first {
		t.Errorf("continuation did not return the earlier Run: %v", err)
	}
	exported, err := client.ExportHistory(ctx, protocol.ExportHistoryRequest{
		SessionKey: snapshot.Info.Key(), Format: protocol.ExportTrajectory,
	}, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("clock-trajectory")})
	if err != nil {
		t.Fatal(err)
	}
	if exported.ThroughRunID != last {
		t.Errorf("trajectory through %q, want last admitted root %q", exported.ThroughRunID, last)
	}
	data, err := client.ReadContent(ctx, exported.File)
	if err != nil {
		t.Fatal(err)
	}
	var trace protocol.Trajectory
	if err := json.Unmarshal(data, &trace, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	if len(trace.Runs) != 2 || trace.Runs[0].ID != first || trace.Runs[1].ID != last {
		t.Errorf("trajectory changed admission order: %v", trace.Runs)
	}
	var timeline []string
	for _, entry := range trace.Entries {
		if entry.Kind == "run" {
			timeline = append(timeline, entry.RunID)
		}
	}
	if len(timeline) != 2 || timeline[0] != last || timeline[1] != first {
		t.Errorf("clock correction lost from timeline: %v", timeline)
	}
	roundtrip, err := api.exportArchive(ctx, session.ID)
	if err != nil || len(roundtrip.Runs) != 2 || roundtrip.Runs[1].ID != last || !roundtrip.Runs[1].StartedAt.Equal(original.Runs[1].StartedAt) {
		t.Errorf("archived order or timestamps changed: %v", err)
	}
	proposal := historyProposal(t, host.Endpoint(), session.ID, first, protocol.HistoryRollback)
	proposal.Scope = protocol.RollbackHistory
	review := reviewChange(t, host.Endpoint(), proposal)
	if review.Retained != 1 || review.Removed != 1 || len(review.AffectedRoots) != 1 || review.AffectedRoots[0] != last {
		t.Fatalf("rollback retained %d, removed %d, affected %v, want only %q removed", review.Retained, review.Removed, review.AffectedRoots, last)
	}
	if _, err := callSessionRollback(ctx, host.Endpoint(), protocol.Confirmation{Preview: review.Preview}, fixtureCommandKey("keep-first-by-order")); err != nil {
		t.Fatal(err)
	}
	kept, err := api.exportArchive(ctx, session.ID)
	if err != nil || len(kept.Runs) != 1 || kept.Runs[0].ID != first || len(kept.Items) != 2 || len(kept.Runs[0].Messages) != 2 {
		t.Fatalf("rollback did not preserve just the first exchange: %v", err)
	}
}

package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/workbenchdb"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestAttachmentSnapshotFollowsPendingRun(t *testing.T) {
	directory := t.TempDir()

	store := openPersistentWorkbench(t, directory)
	database := inspectWorkbenchDatabase(t, directory)
	assertSnapshots := func(want int) {
		t.Helper()
		var count int
		if err := database.QueryRow(`SELECT count(*) FROM authoring_records WHERE key GLOB 'attachment/*'`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != want {
			t.Fatalf("durable input snapshots = %d, want %d", count, want)
		}
	}
	const session = "ses_attachment"
	const otherSession = "ses_other_attachment"
	const attachmentContent = "original attached text"
	const attachmentName = "attachment.txt"
	message := authoring.Message{Text: strings.Repeat("P", 1<<20), Attachments: []authoring.PlacedAttachment{{Attachment: authoring.Attachment{
		ID: attachmentName, Name: attachmentName, Kind: protocol.InputAttachment,
		Path: filepath.Join(directory, attachmentName), Size: int64(len(attachmentContent)),
	}}}}
	blocks := []protocol.InputBlock{
		{Kind: protocol.InputText, Text: message.Text},
		{Kind: protocol.InputAttachment, Ref: "content_attachment", SHA256: protocol.ContentDigest([]byte(attachmentContent))},
	}
	prepared, err := store.PrepareAttachments(t.Context(), message, blocks[1:])
	if err != nil {
		t.Fatal(err)
	}
	assertSnapshots(0)
	queue := store.Queue()
	stage := func(sessionID string) authoring.CommandID {
		t.Helper()
		commandID := mutation.NewCommandID()
		if _, err := queue.EnqueueCommand(commandID, sessionID, message, authoring.RunOptions{}, workbench.BehindWaiting); err != nil {
			t.Fatal(err)
		}
		if _, claimed := queue.BeginDispatch(sessionID); !claimed {
			t.Fatal("did not claim the queued command")
		}
		if _, err := queue.PrepareDispatch(sessionID, commandID, dispatchTarget(sessionID), authoring.UnprotectedGuard(), prepared); err != nil {
			t.Fatal(err)
		}
		return commandID
	}
	commandID := stage(session)
	otherCommandID := stage(otherSession)
	assertSnapshots(2)
	var bodyBytes, blockCount int
	if err := database.QueryRow("SELECT length(body), json_array_length(CAST(body AS TEXT)) FROM authoring_records WHERE key GLOB 'attachment/*' LIMIT 1").Scan(&bodyBytes, &blockCount); err != nil {
		t.Fatal(err)
	}
	t.Logf("stored attachment snapshot: %d bytes, %d blocks", bodyBytes, blockCount)
	if blockCount != len(message.Attachments) {
		t.Fatalf("durable snapshot block count = %d, want %d", blockCount, len(message.Attachments))
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openPersistentWorkbench(t, directory)
	queue = store.Queue()
	assertRecovered := func(sessionID string) {
		t.Helper()
		pending, found := queue.Head(sessionID)
		if !found {
			t.Fatalf("pending command in %s disappeared after reopen", sessionID)
		}
		replayed, err := store.ReplayStart(sessionID, pending.Command.CommandID)
		if err != nil || !slices.Equal(replayed.Input, blocks) {
			t.Fatalf("recovered input = %+v, %v", replayed.Input, err)
		}
	}
	assertRecovered(session)
	if retired, err := queue.SettleDispatch(session, commandID); err != nil || !retired {
		t.Fatalf("settlement = %t, %v", retired, err)
	}
	assertSnapshots(1)
	if _, err := store.ReplayStart(session, commandID); !errors.Is(err, authoring.ErrCommandNotDispatched) {
		t.Fatalf("redelivery after settlement = %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openPersistentWorkbench(t, directory)
	queue = store.Queue()
	assertRecovered(otherSession)
	if _, err := database.Exec("DELETE FROM authoring_records WHERE key = ?", "attachment/"+otherSession+"/start/"+string(otherCommandID)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReplayStart(otherSession, otherCommandID); !errors.Is(err, authoring.ErrCommandInputUnavailable) {
		t.Fatalf("redelivery after captured input loss = %v", err)
	}
	if retired, err := queue.SettleDispatch(otherSession, otherCommandID); err != nil || !retired {
		t.Fatalf("settlement of other command = %t, %v", retired, err)
	}
	assertSnapshots(0)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if history := openPersistentWorkbench(t, directory).History(); len(history) != 1 || !history[0].Equal(message) {
		t.Fatalf("reopened history = %+v, want one recall entry for the repeated prompt", history)
	}
}

func openPersistentWorkbench(t *testing.T, directory string) *workbench.Store {
	t.Helper()
	store, err := workbenchdb.OpenDirectory(directory)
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

func TestSteerAttachmentCanExceedSessionRecordLimit(t *testing.T) {
	const sessionID = "ses_steer_attachment"
	directory := t.TempDir()
	store := openPersistentWorkbench(t, directory)
	text := strings.Repeat("x", workbench.MaxStateRecordBytes+1)
	file := authoring.Attachment{
		ID: "log", Name: "build.log", Path: filepath.Join(directory, "build.log"),
		Kind: protocol.InputAttachment, MimeType: "text/plain", Size: int64(len(text)),
	}
	message := authoring.Message{Text: "inspect the build log", Attachments: []authoring.PlacedAttachment{{Attachment: file, SpaceAfter: true}}}
	source := authoring.Message{Text: "/steer " + message.Text, Attachments: message.Attachments}
	if err := store.SaveDraft(sessionID, workbench.Draft{Message: source}); err != nil {
		t.Fatal(err)
	}
	input := []protocol.InputBlock{
		{Kind: protocol.InputText, Text: message.Text},
		{Kind: protocol.InputAttachment, Ref: "content_log", SHA256: protocol.ContentDigest([]byte(text))},
	}
	prepared, err := store.PrepareAttachments(t.Context(), message, input[1:])
	if err != nil {
		t.Fatal(err)
	}
	draft := authoring.SteerDraft{
		SteerTarget: authoring.SteerTarget{CommandID: mutation.NewCommandID(), RunID: "run_steer_attachment", HistoryID: "history_steer_attachment", Condition: "observed-steer-condition"},
		Message:     message,
	}
	pending, err := workbench.NewPendingSteer(sessionID, draft, time.Now(), authoring.UnprotectedGuard())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.StagePendingSteer(pending, source, prepared); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openPersistentWorkbench(t, directory)
	restored, found := reopened.PendingSteer(sessionID)
	if !found {
		t.Fatal("reopened Workbench lost the pending steer")
	}
	replay, err := reopened.ReplaySteer(sessionID, restored.CommandID())
	if err != nil {
		t.Fatal(err)
	}
	if replay.SteerTarget != draft.SteerTarget || !slices.Equal(replay.Input, input) {
		t.Fatal("reopened steer did not retain its original target and exact input")
	}
}

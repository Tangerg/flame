package main

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/workbenchdb"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func dispatchTarget(sessionID string) protocol.StartTarget {
	return protocol.StartTarget{Kind: protocol.StartExisting, SessionID: sessionID, HistoryID: "history_" + sessionID, Condition: "observed-start-condition"}
}

func TestWorkbenchSettlesDispatchWhenPromptHistoryFills(t *testing.T) {
	const (
		sessionID       = "ses_01"
		retainedPrompts = 15
		quotedTextBytes = 512 << 10
	)
	directory := t.TempDir()
	open := func() *workbench.Store {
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
	store := open()
	quoted := strings.Repeat("\"", quotedTextBytes)
	prompt := func(index int) authoring.Message {
		return authoring.Message{Text: strconv.Itoa(index) + ": " + quoted}
	}
	for i := range retainedPrompts {
		if err := store.MoveDraftToHistory(sessionID, prompt(i)); err != nil {
			t.Fatal(err)
		}
	}
	queue := store.Queue()
	message := prompt(retainedPrompts)
	first, err := queue.EnqueueCommand(mutation.NewCommandID(), sessionID, message, authoring.RunOptions{}, workbench.BehindWaiting)
	if err != nil {
		t.Fatal(err)
	}
	next, err := queue.EnqueueCommand(mutation.NewCommandID(), sessionID, authoring.Message{Text: "next prompt"}, authoring.RunOptions{}, workbench.BehindWaiting)
	if err != nil {
		t.Fatal(err)
	}
	if head, ok := queue.BeginDispatch(sessionID); !ok || head.Command.CommandID != first.CommandID {
		t.Fatal("queue did not dispatch the oldest prompt")
	}
	input, err := store.PrepareAttachments(t.Context(), message, nil)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := authoring.NewProtectedGuard("original-store", time.Unix(4_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queue.PrepareDispatch(sessionID, first.CommandID, dispatchTarget(sessionID), replay, input); err != nil {
		t.Fatal(err)
	}
	if retired, err := queue.SettleDispatch(sessionID, first.CommandID); err != nil || !retired {
		t.Fatalf("acknowledged prompt retirement = %t, %v", retired, err)
	}
	savedDraft := authoring.Message{Text: "still editing"}
	if err := store.SaveDraft(sessionID, workbench.Draft{Message: savedDraft}); err != nil {
		t.Fatal(err)
	}
	pasted := authoring.Message{Text: strings.Repeat("x", workbench.MaxStateRecordBytes)}
	if err := store.MoveDraftToHistory(sessionID, pasted); err == nil {
		t.Fatal("cleared a draft that could not fit in history")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := open()
	if draft, ok := reopened.Draft(sessionID); !ok || !draft.Message.Equal(savedDraft) {
		t.Fatal("failed history move lost the saved draft")
	}
	history := reopened.History()
	if len(history) != retainedPrompts || !history[0].Equal(prompt(1)) || !history[len(history)-1].Equal(message) {
		t.Fatalf("reopened history has %d prompts and did not retain the newest entries", len(history))
	}
	queue = reopened.Queue()
	if retired, err := queue.SettleDispatch(sessionID, first.CommandID); err != nil || retired {
		t.Fatalf("repeated acknowledgement = %t, %v", retired, err)
	}
	if head, ok := queue.BeginDispatch(sessionID); !ok || head.Command.CommandID != next.CommandID {
		t.Fatal("acknowledged prompt still blocks the next queued prompt")
	}
}

func TestWorkbenchQueueReopensItsCommittedEntries(t *testing.T) {
	const sessionID = "ses_01"
	directory := t.TempDir()
	openQueue := func() (*workbench.Store, *workbench.Queue) {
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
		return store, store.Queue()
	}
	store, queue := openQueue()
	first, err := queue.EnqueueCommand(mutation.NewCommandID(), sessionID, authoring.Message{Text: "first"}, authoring.RunOptions{}, workbench.BehindWaiting)
	if err != nil {
		t.Fatal(err)
	}
	second, err := queue.EnqueueCommand(mutation.NewCommandID(), sessionID, authoring.Message{Text: "second"}, authoring.RunOptions{}, workbench.BehindWaiting)
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.Promote(sessionID, second.ID); err != nil {
		t.Fatal(err)
	}
	if err := queue.Hold(sessionID, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopenedStore, reopened := openQueue()
	entries := reopened.Snapshot(sessionID).Entries
	if len(entries) != 2 || entries[0].ID != second.ID || entries[1].ID != first.ID {
		t.Fatalf("reopened entries = %+v, want %s then %s", entries, second.ID, first.ID)
	}
	if entries[1].Held {
		t.Fatal("the previous terminal's editing claim survived reopening")
	}
	head, started := reopened.BeginDispatch(sessionID)
	if !started || head.Command.CommandID != second.CommandID || head.Command.Message.Text != second.Message.Text {
		t.Fatalf("reopened queue offered %+v, %t, want %+v", head, started, second)
	}

	prepared, err := reopenedStore.PrepareAttachments(t.Context(), head.Command.Message, nil)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := authoring.NewProtectedGuard("original-store", time.Unix(4_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.PrepareDispatch(sessionID, head.Command.CommandID, dispatchTarget(sessionID), replay, prepared); err != nil {
		t.Fatal(err)
	}
	canceled, err := reopened.StageCancellation(sessionID, head.Command.CommandID, replay)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := reopenedStore.ReplayStart(sessionID, canceled.Command.CommandID)
	if err != nil {
		t.Fatal(err)
	}
	if err := reopenedStore.Close(); err != nil {
		t.Fatal(err)
	}

	recoveredStore, recovered := openQueue()
	recovered.ReleasePreparation(sessionID)
	pending, found := recovered.Head(sessionID)
	if !found || pending.Dispatch == nil || pending.Dispatch.Replay != replay ||
		pending.Cancellation() == nil || *pending.Cancellation() != *canceled.Cancellation() {
		t.Fatalf("recovered dispatch = %+v, want original cancellation %v", pending, canceled.Cancellation())
	}
	original, err := recoveredStore.ReplayStart(sessionID, pending.Command.CommandID)
	if err != nil || !reflect.DeepEqual(original, expected) {
		t.Fatalf("replay = %+v, %v, want %+v", original, err, expected)
	}
	if _, started := recovered.BeginDispatch(sessionID); started {
		t.Fatal("another prompt bypassed the unsettled cancellation")
	}
	if _, err := recovered.SettleDispatch(sessionID, second.CommandID); !errors.Is(err, workbench.ErrDispatchCanceling) {
		t.Fatalf("start acknowledgement settled a cancellation: %v", err)
	}
	if retired, err := recovered.Retire(sessionID, second.CommandID); err != nil || !retired {
		t.Fatalf("cancellation retirement = %t, %v", retired, err)
	}
	edited := authoring.Message{Text: "edited first prompt"}
	if err := recovered.Update(sessionID, first.ID, edited); err != nil {
		t.Fatal(err)
	}
	waiting := recovered.Snapshot(sessionID).Entries
	if len(waiting) != 1 || waiting[0].ID != first.ID ||
		waiting[0].CommandID == first.CommandID || !waiting[0].Message.Equal(edited) {
		t.Fatalf("edited queue = %+v", waiting)
	}
	if err := recoveredStore.Close(); err != nil {
		t.Fatal(err)
	}
	settledStore, settled := openQueue()
	history := settledStore.History()
	if len(history) != 1 || !history[0].Equal(second.Message) {
		t.Fatalf("reopened history = %+v, want the retired prompt", history)
	}
	if entries := settled.Snapshot(sessionID).Entries; len(entries) != 1 || !entries[0].Message.Equal(edited) {
		t.Fatalf("reopened queue = %+v, want only the remaining prompt", entries)
	}
}

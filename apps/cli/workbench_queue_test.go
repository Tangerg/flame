package main

import (
	"errors"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/localstate"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func openPersistentWorkbench(t *testing.T, directory string) *workbench.Store {
	t.Helper()
	store, err := localstate.Root(directory).OpenWorkbench(settings.Runtime{Endpoint: "http://127.0.0.1:1"}, "workbench-test")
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

func enqueuePrompt(t *testing.T, queue *workbench.Queue, sessionID string, message authoring.Message) authoring.PromptID {
	t.Helper()
	id, err := queue.Enqueue(sessionID, message, authoring.RunOptions{}, workbench.BehindWaiting)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func stagePrompt(t *testing.T, queue *workbench.Queue, sessionID string, id authoring.PromptID, attachments ...protocol.InputBlock) {
	t.Helper()
	if prompt, offered := queue.BeginDispatch(sessionID); !offered || prompt.ID != id {
		t.Fatalf("queue offered %+v, %t, want prompt %s", prompt, offered, id)
	}
	target := protocol.StartTarget{Kind: protocol.StartExisting, SessionID: sessionID, HistoryID: "history_" + sessionID, Condition: "observed-start-condition"}
	if _, err := queue.StageStart(sessionID, id, retainedCommand(), target, attachments); err != nil {
		t.Fatal(err)
	}
}

func retainedCommand() mutation.Command {
	return mutation.Command{ID: mutation.NewCommandID(), Until: time.Unix(4_000, 0).UTC()}
}

func TestWorkbenchSettlesASentPromptWhileItsHistoryIsFull(t *testing.T) {
	const (
		sessionID       = "ses_01"
		retainedPrompts = 15
		promptBytes     = 1 << 20
	)
	directory := t.TempDir()
	store := openPersistentWorkbench(t, directory)
	prompt := func(index int) authoring.Message {
		return authoring.Message{Text: strconv.Itoa(index) + ": " + strings.Repeat("\"", promptBytes)}
	}
	for i := range retainedPrompts {
		if err := store.MoveDraftToHistory(sessionID, prompt(i)); err != nil {
			t.Fatal(err)
		}
	}
	queue := store.Queue()
	sent := enqueuePrompt(t, queue, sessionID, prompt(retainedPrompts))
	next := enqueuePrompt(t, queue, sessionID, authoring.Message{Text: "next prompt"})
	stagePrompt(t, queue, sessionID, sent)
	if settled, err := queue.Settle(sessionID, sent); err != nil || !settled {
		t.Fatalf("acknowledged prompt = %t, %v", settled, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store = openPersistentWorkbench(t, directory)
	history := store.History()
	if len(history) != retainedPrompts || !history[0].Equal(prompt(1)) || !history[len(history)-1].Equal(prompt(retainedPrompts)) {
		t.Fatalf("reopened history has %d prompts and did not retain the newest ones", len(history))
	}
	queue = store.Queue()
	if settled, err := queue.Settle(sessionID, sent); err != nil || settled {
		t.Fatalf("repeated acknowledgement = %t, %v", settled, err)
	}
	if prompt, offered := queue.BeginDispatch(sessionID); !offered || prompt.ID != next {
		t.Fatal("the acknowledged prompt still blocks the next one")
	}
}

func TestWorkbenchQueueSurvivesReopening(t *testing.T) {
	const sessionID = "ses_01"
	directory := t.TempDir()
	reopen := func(store *workbench.Store) (*workbench.Store, *workbench.Queue) {
		t.Helper()
		if store != nil {
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
		}
		store = openPersistentWorkbench(t, directory)
		return store, store.Queue()
	}
	store, queue := reopen(nil)
	first := enqueuePrompt(t, queue, sessionID, authoring.Message{Text: "first"})
	file := authoring.Attachment{
		ID: "log", Name: "build.log", Path: filepath.Join(directory, "build.log"), Kind: protocol.InputAttachment, MimeType: "text/plain", Size: 3,
	}
	message := authoring.Message{Text: "second", Attachments: []authoring.PlacedAttachment{{Attachment: file, Offset: len("second")}}}
	second := enqueuePrompt(t, queue, sessionID, message)
	if err := queue.Promote(sessionID, second); err != nil {
		t.Fatal(err)
	}
	if err := queue.Hold(sessionID, first); err != nil {
		t.Fatal(err)
	}

	store, queue = reopen(store)
	waiting := queue.View(sessionID).Waiting
	if len(waiting) != 2 || waiting[0].ID != second || waiting[1].ID != first {
		t.Fatalf("reopened queue = %+v, want %s then %s", waiting, second, first)
	}
	if waiting[1].Held {
		t.Fatal("the previous terminal still holds a prompt for editing")
	}
	upload := protocol.InputBlock{Kind: protocol.InputAttachment, Ref: "content_log", SHA256: protocol.ContentDigest([]byte("log"))}
	stagePrompt(t, queue, sessionID, second, upload)
	if err := queue.Requeue(sessionID, second); err != nil {
		t.Fatal(err)
	}
	store, queue = reopen(store)
	waiting = queue.View(sessionID).Waiting
	if len(waiting) != 2 || waiting[0].ID != second || !reflect.DeepEqual(waiting[0].Uploaded, []protocol.InputBlock{upload}) {
		t.Fatalf("the requeued prompt lost its upload: %+v", waiting)
	}
	if err := queue.Update(sessionID, second, message); err != nil {
		t.Fatal(err)
	}
	if !queue.View(sessionID).Waiting[0].NeedsUpload() {
		t.Fatal("editing the prompt kept its previous upload")
	}
	stagePrompt(t, queue, sessionID, second, upload)
	sent, err := queue.StageCancellation(sessionID, retainedCommand())
	if err != nil {
		t.Fatal(err)
	}

	store, queue = reopen(store)
	if recovered, found := queue.PendingStart(sessionID); !found || !reflect.DeepEqual(recovered, sent) {
		t.Fatalf("recovered start = %+v, want %+v", recovered, sent)
	}
	if prompt, offered := queue.BeginDispatch(sessionID); offered {
		t.Fatalf("%s went out ahead of an unsettled cancellation", prompt.ID)
	}
	if _, err := queue.Settle(sessionID, second); !errors.Is(err, workbench.ErrAwaitingCancellation) {
		t.Fatalf("the start settled a canceled prompt: %v", err)
	}
	if retired, err := queue.Retire(sessionID, second); err != nil || !retired {
		t.Fatalf("canceled prompt = %t, %v", retired, err)
	}
	edited := authoring.Message{Text: "edited first prompt"}
	if err := queue.Update(sessionID, first, edited); err != nil {
		t.Fatal(err)
	}

	store, queue = reopen(store)
	if history := store.History(); len(history) != 1 || !history[0].Equal(message) {
		t.Fatalf("reopened history = %+v, want the canceled prompt", history)
	}
	if view := queue.View(sessionID); view.Sending != nil || len(view.Waiting) != 1 || view.Waiting[0].ID != first || !view.Waiting[0].Message.Equal(edited) {
		t.Fatalf("reopened queue = %+v, want only the edited prompt under its old identity", view)
	}
}

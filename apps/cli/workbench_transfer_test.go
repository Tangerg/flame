package main

import (
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
)

func TestDraftTransferDoesNotPublishHalfOfAMove(t *testing.T) {
	const source = "ses_transfer_source"
	const destination = "ses_transfer_destination"
	directory := t.TempDir()
	assertDraft := func(store *workbench.Store, id string, want workbench.Draft) {
		t.Helper()
		if draft, _ := store.Draft(id); !draft.Equal(want) {
			t.Fatalf("session %s draft = %q at %+v, want %q at %+v", id, draft.Text, draft.Selection, want.Text, want.Selection)
		}
	}
	store := openPersistentWorkbench(t, directory)
	moving := workbench.Draft{
		Message:   authoring.Message{Text: "edited source draft"},
		Selection: &workbench.DraftSelection{Cursor: workbench.DraftPoint{Byte: 6}},
	}
	before := workbench.Draft{
		Message:   authoring.Message{Text: "destination draft"},
		Selection: &workbench.DraftSelection{Anchor: workbench.DraftPoint{Byte: 4}},
	}
	remaining := workbench.Draft{
		Message:   authoring.Message{Text: "source baseline"},
		Selection: &workbench.DraftSelection{},
	}
	if err := store.SaveDraft(source, moving); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDraft(destination, before); err != nil {
		t.Fatal(err)
	}
	activation := workbench.SessionActivation{SessionID: destination, WorkspacePath: t.TempDir()}.
		TransferringDraftFrom(source, remaining)
	resumeWrites := runtimefixture.RefuseWorkbenchWrites(t, t.Context(), directory, "UPDATE ON drafts WHEN old.key = '"+source+"'")
	if _, err := store.ActivateSession(activation); err == nil {
		t.Fatal("transfer succeeded without updating its source")
	}
	assertDraft(store, source, moving)
	assertDraft(store, destination, before)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	resumeWrites()
	store = openPersistentWorkbench(t, directory)
	assertDraft(store, source, moving)
	assertDraft(store, destination, before)
	if _, err := store.ActivateSession(activation); err != nil {
		t.Fatal(err)
	}
	merged := workbench.Draft{Message: authoring.Message{Text: before.Text + "\n\n" + moving.Text}}
	assertDraft(store, source, remaining)
	assertDraft(store, destination, merged)

	selection := workbench.DraftSelection{Anchor: workbench.DraftPoint{Byte: 2}, Cursor: workbench.DraftPoint{Byte: 5}}
	moved := workbench.Draft{Message: remaining.Message, Selection: &selection}
	if err := store.SaveDraft(source, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ActivateSession(activation); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openPersistentWorkbench(t, directory)
	assertDraft(store, source, moved)
	assertDraft(store, destination, merged)
}

package main

import (
	"database/sql"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/workbenchdb"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
)

func inspectWorkbenchDatabase(t *testing.T, directory string) *sql.DB {
	t.Helper()
	address := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(directory, "authoring.db")), RawQuery: "mode=rw"}
	database, err := sql.Open("sqlite", address.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Error(err)
		}
	})
	return database
}

func TestDraftTransferDoesNotPublishHalfOfAMove(t *testing.T) {
	const source = "ses_transfer_source"
	const destination = "ses_transfer_destination"
	directory := t.TempDir()
	openStore := func() *workbench.Store {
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
	assertDraft := func(store *workbench.Store, id string, want workbench.Draft) {
		t.Helper()
		if draft, _ := store.Draft(id); !draft.Equal(want) {
			t.Fatalf("session %s draft = %q at %+v, want %q at %+v", id, draft.Text, draft.Selection, want.Text, want.Selection)
		}
	}
	store := openStore()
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
	database := inspectWorkbenchDatabase(t, directory)
	if _, err := database.Exec(`CREATE TRIGGER refuse_source_write
		BEFORE UPDATE ON authoring_records WHEN old.key = 'session/` + source + `'
		BEGIN SELECT RAISE(ABORT, 'source draft write refused'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ActivateSession(activation); err == nil {
		t.Fatal("transfer succeeded without updating its source")
	}
	assertDraft(store, source, moving)
	assertDraft(store, destination, before)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openStore()
	assertDraft(store, source, moving)
	assertDraft(store, destination, before)
	if _, err := database.Exec(`DROP TRIGGER refuse_source_write`); err != nil {
		t.Fatal(err)
	}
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
	store = openStore()
	assertDraft(store, source, moved)
	assertDraft(store, destination, merged)
}

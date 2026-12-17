package terminal

import (
	"context"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/core/input"
)

func TestAutosaveRetriesSameDraftAfterWriteFailure(t *testing.T) {
	connection, source := openSessionNavigationRuntime(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	directory := t.TempDir()
	store, err := openTestWorkbench(t, directory)
	if err != nil {
		t.Fatal(err)
	}
	const baseline = "saved draft"
	if err := store.SaveDraft(source.ID, workbench.Draft{Message: authoring.Message{Text: baseline}}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	config := sessionNavigationConfig(connection, source)
	config.OpenWorkbench = persistentTestWorkbench(directory)
	host, stop, currentStore := runUIFromConfig(t, config)
	defer stop()
	host.Shows(t, baseline)
	database := inspectSessionWorkbench(t, directory)
	if _, err := database.ExecContext(ctx, `CREATE TRIGGER refuse_draft_write
		BEFORE UPDATE ON authoring_records
		BEGIN SELECT RAISE(ABORT, 'draft write refused'); END`); err != nil {
		t.Fatal(err)
	}
	replaceDraft := func() {
		t.Helper()
		if !host.Send(input.Key{Code: input.Character, Rune: 'a', Mods: input.Alt}) || !host.Type("/preview ") {
			t.Fatal("terminal refused to replace the selected draft")
		}
		host.Shows(t, "/preview")
	}
	replaceDraft()
	const writeFailure = "workbench: commit workbench state"
	host.Shows(t, writeFailure)
	if draft, _ := currentStore().Draft(source.ID); draft.Text != baseline {
		t.Fatalf("failed autosave changed the stored draft to %q", draft.Text)
	}
	if _, err := database.ExecContext(ctx, "DROP TRIGGER refuse_draft_write"); err != nil {
		t.Fatal(err)
	}
	replaceDraft()
	host.Until(t, "the same draft to be saved after the write failure", func() bool {
		draft, _ := currentStore().Draft(source.ID)
		return draft.Text == "/preview "
	})
	host.Hides(t, writeFailure)
}

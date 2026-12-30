package terminal

import (
	"context"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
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
	resumeWrites := runtimefixture.RefuseWorkbenchWrites(t, ctx, directory, "UPDATE ON drafts")
	replaceDraft := func() {
		t.Helper()
		if !host.Send(input.Key{Code: input.Character, Rune: 'a', Mods: input.Alt}) || !host.Type("/browse ") {
			t.Fatal("terminal refused to replace the selected draft")
		}
		host.Shows(t, "/browse")
	}
	replaceDraft()
	const writeFailure = "could not save the draft"
	host.Shows(t, writeFailure)
	if draft, _ := currentStore().Draft(source.ID); draft.Text != baseline {
		t.Fatalf("failed autosave changed the stored draft to %q", draft.Text)
	}
	resumeWrites()
	replaceDraft()
	host.Until(t, "the same draft to be saved after the write failure", func() bool {
		draft, _ := currentStore().Draft(source.ID)
		return draft.Text == "/browse "
	})
	host.Hides(t, writeFailure)
}

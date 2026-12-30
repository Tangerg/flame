package terminal

import (
	"context"
	"database/sql/driver"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/oolong/ui/core/input"
	modernsqlite "modernc.org/sqlite"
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

func TestTypingWhileADraftIsBeingSaved(t *testing.T) {
	if !disttest.RunSQLiteFixture(t, 30*time.Second) {
		return
	}
	writing, resume := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(resume) })
	hold := sync.OnceFunc(func() {
		close(writing)
		<-resume
	})
	if err := modernsqlite.RegisterScalarFunction("hold_autosave", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			hold()
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}

	connection, source := openSessionNavigationRuntime(t)
	directory := t.TempDir()
	config := sessionNavigationConfig(connection, source)
	config.OpenWorkbench = persistentTestWorkbench(directory)
	host, stop, currentStore := runUIFromConfig(t, config)
	defer stop()
	defer release()
	host.Shows(t, "Ask flame")
	db := runtimefixture.WorkbenchDatabase(t, directory)
	if _, err := db.ExecContext(t.Context(), `CREATE TRIGGER pause BEFORE INSERT ON drafts
		BEGIN SELECT hold_autosave(); END`); err != nil {
		t.Fatal(err)
	}

	if !host.Type("first") {
		t.Fatal("terminal refused the first edit")
	}
	select {
	case <-writing:
	case <-time.After(5 * time.Second):
		t.Fatal("the first edit did not reach SQLite")
	}
	if !host.Type(" and second") {
		t.Fatal("terminal refused the next edit")
	}
	host.Shows(t, "first and second")
	if _, exists := currentStore().Draft(source.ID); exists {
		t.Fatal("the workbench exposed the uncommitted draft")
	}
	if !host.Send(input.Key{Code: input.Character, Rune: 's', Mods: input.Ctrl}) {
		t.Fatal("terminal refused to stash the draft")
	}
	release()
	host.Shows(t, "stashed prompt")
	stop()
	if _, err := db.ExecContext(t.Context(), "DROP TRIGGER pause"); err != nil {
		t.Fatal(err)
	}
	store, err := openTestWorkbench(t, directory)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := store.Draft(source.ID); exists {
		t.Fatal("the first save brought back the stashed draft")
	}
	if stashes := store.Stashes(); len(stashes) != 1 || stashes[0].Message.Text != "first and second" {
		t.Fatalf("stashes = %+v, want the visible draft", stashes)
	}
}

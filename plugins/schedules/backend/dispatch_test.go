package main

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/plugins/schedules/internal/sqlite"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestCapturedRuntimeTargetSurvivesRestartAndRefusesAnotherStore(t *testing.T) {
	original := protocol.Store{ID: "original", Generation: "first"}
	path := filepath.Join(t.TempDir(), "schedules.db")
	db, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := pluginstorage.BindRuntimeTarget(t.Context(), db, original); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := pluginstorage.BindRuntimeTarget(t.Context(), db, original); err != nil {
		t.Fatal(err)
	}
	for _, replaced := range []protocol.Store{{ID: "another", Generation: original.Generation}, {ID: original.ID, Generation: "second"}} {
		if err := pluginstorage.BindRuntimeTarget(t.Context(), db, replaced); !errors.Is(err, pluginstorage.ErrRuntimeTargetConflict) {
			t.Fatalf("replaced target %+v: %v", replaced, err)
		}
	}
	if err := pluginstorage.CheckRuntimeTarget(t.Context(), db, original); err != nil {
		t.Fatal(err)
	}
}

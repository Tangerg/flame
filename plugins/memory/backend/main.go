package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/plugins/memory/internal/sqlite"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

const toolSummary = "Remember and recall facts, decisions and preferences across sessions."

func run(ctx context.Context, database string) (err error) {
	db, err := sqlite.Open(ctx, database)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	unit, err := newUnit(db, sqlite.NewAgentMemoryStore(db), filesystem.DirectoryResolver{})
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.MainWithReceipts("memory", run) }

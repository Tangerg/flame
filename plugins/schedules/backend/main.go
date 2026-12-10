package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"

	"github.com/Tangerg/flame/plugins/schedules/internal/sqlite"
)

const toolSummary = "Create and manage recurring schedules that start new agent sessions automatically."

func run(ctx context.Context, data string) (err error) {
	db, err := sqlite.Open(ctx, filepath.Join(data, "schedules.db"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	unit, err := newUnit(db, sqlite.NewScheduleStore(db), filesystem.DirectoryResolver{})
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.Main("schedules", run) }

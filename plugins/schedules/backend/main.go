package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"

	"github.com/Tangerg/flame/plugins/schedules/internal/sqlite"
)

const toolSummary = "Create and manage recurring schedules that start new agent sessions automatically."

func run(ctx context.Context, database string) (err error) {
	db, err := sqlite.Open(ctx, database)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	unit, err := newUnit(db)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.MainWithReceipts("schedules", run) }

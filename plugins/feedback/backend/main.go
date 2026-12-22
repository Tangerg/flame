package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/frame/runtime/sqlite"
)

func run(ctx context.Context, database string) (returned error) {
	db, err := sqlite.OpenSchema(ctx, database, []string{pluginstorage.CommandsSchema})
	if err != nil {
		return err
	}
	defer func() { returned = errors.Join(returned, db.Close()) }()
	unit, err := newUnit(db)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.MainWithReceipts("feedback", run) }

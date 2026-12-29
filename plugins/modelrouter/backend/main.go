package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

func run(ctx context.Context, data string) (err error) {
	db, err := framesqlite.OpenSchema(ctx, filepath.Join(data, "modelrouter.db"), []string{pluginstorage.CommandsSchema, policies.Schema()})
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

func main() { backend.Main(run) }

package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/frame/sdk/go/sqlite"
)

func run(ctx context.Context, directory string) (err error) {
	db, err := sqlite.OpenSchema(ctx, filepath.Join(directory, "methods.db"), []string{pluginstorage.CommandsSchema, methodSchema})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	worker := &connector{store: store{db}, wake: make(chan struct{}, 1)}
	unit, err := newUnit(worker)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.Main("methods", run) }

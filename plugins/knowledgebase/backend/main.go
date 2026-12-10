package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func run(ctx context.Context, data string) (err error) {
	store, err := openStore(ctx, filepath.Join(data, "knowledgebase.db"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.db.Close()) }()
	unit, err := newUnit(store)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.Main("knowledge base", run) }

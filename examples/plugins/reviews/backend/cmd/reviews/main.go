package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func main() { backend.MainWithReceipts("reviews", run) }

func run(ctx context.Context, database string) (err error) {
	store, err := openStore(ctx, database)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	unit, err := newUnit(store)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

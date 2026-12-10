package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func main() { backend.Main("reviews", run) }

func run(ctx context.Context, data string) (err error) {
	store, err := openStore(ctx, data)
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

package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func run(ctx context.Context, database string) (err error) {
	learner, err := openLearner(ctx, database)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, learner.db.Close()) }()
	unit, err := newUnit(learner)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.MainWithReceipts("skill learning", run) }

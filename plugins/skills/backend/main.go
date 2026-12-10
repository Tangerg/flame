package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func run(ctx context.Context, data string) (err error) {
	learner, err := openLearner(ctx, filepath.Join(data, "learning.db"))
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

func main() { backend.Main("skill learning", run) }

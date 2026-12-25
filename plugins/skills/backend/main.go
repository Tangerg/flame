package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func run(ctx context.Context, data string) (err error) {
	db, err := openDatabase(ctx, filepath.Join(data, "skills.db"))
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

func main() { backend.Main("skills", run) }

package main

import (
	"context"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func run(ctx context.Context, data string) error {
	unit, err := newUnit(filepath.Join(data, "scratch"))
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.Main("sandbox", run) }

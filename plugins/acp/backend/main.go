package main

import (
	"context"
	"os"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func run(ctx context.Context, data string) error {
	profiles, err := readAgents(os.Getenv("OPENCODE_EXECUTABLE"), os.Getenv("FLAME_ACP_AGENTS"))
	if err != nil {
		return err
	}
	unit, err := newUnit(data, profiles)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.Main(run) }

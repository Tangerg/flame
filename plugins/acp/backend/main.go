package main

import (
	"context"
	"errors"
	"os"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func run(ctx context.Context, database string) (err error) {
	profiles, err := readAgents(os.Getenv("OPENCODE_EXECUTABLE"), os.Getenv("FLAME_ACP_AGENTS"))
	if err != nil {
		return err
	}
	connector, err := openConnector(ctx, database, profiles)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, connector.close()) }()
	unit, err := newUnit(connector)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.MainWithReceipts("acp", run) }

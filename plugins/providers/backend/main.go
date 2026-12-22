package main

import (
	"context"
	"errors"
	"os"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func run(ctx context.Context, database string) (err error) {
	store, err := openStore(ctx, database)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	deployments, err := parseAzureDeployments(os.Getenv(azureDeploymentsVariable))
	if err != nil {
		return err
	}
	unit, err := newUnit(store, deployments)
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.MainWithReceipts("model provider", run) }

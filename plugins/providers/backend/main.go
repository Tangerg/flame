package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func run(ctx context.Context, data string) (err error) {
	store, err := openStore(ctx, filepath.Join(data, "providers.db"))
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

func main() { backend.Main("model provider", run) }

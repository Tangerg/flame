package main

import (
	"context"
	"os"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func run(ctx context.Context, _ string) error {
	deployments, err := parseAzureDeployments(os.Getenv(azureDeploymentsVariable))
	if err != nil {
		return err
	}
	unit, err := newUnit(gateway{http: newModelHTTPClient(), deployments: deployments})
	if err != nil {
		return err
	}
	return backend.Serve(ctx, unit)
}

func main() { backend.Main(run) }

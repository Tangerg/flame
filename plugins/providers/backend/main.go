package main

import (
	"os"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
)

func declare(_ string) (backend.Unit, error) {
	deployments, err := parseAzureDeployments(os.Getenv(azureDeploymentsVariable))
	if err != nil {
		return backend.Unit{}, err
	}
	catalog, err := providers(deployments)
	if err != nil {
		return backend.Unit{}, err
	}
	return catalog.Unit()
}

func main() { backend.Main(declare) }

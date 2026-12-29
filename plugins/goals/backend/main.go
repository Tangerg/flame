package main

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/goalworkflow"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	goalcontract "github.com/Tangerg/flame/sdk/go/plugin/goalworkflow"
	frame "github.com/Tangerg/frame/sdk/go"
)

const contribution = "goal-workflow"

func newUnit(_ string) (backend.Unit, error) {
	contract, err := goalcontract.Contract()
	if err != nil {
		return backend.Unit{}, err
	}
	method, err := goalcontract.DecideMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	decider, err := method.ImplementQuery(func(_ context.Context, request goalworkflow.Request) (goalworkflow.Decision, error) {
		return decide(request), nil
	})
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{contribution: contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{Contributions: map[string][]frame.Implementation{contribution: {decider}}}, nil
		},
	}, nil
}

func main() { backend.Main(newUnit) }

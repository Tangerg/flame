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

func run(ctx context.Context, _ string) error {
	contract, err := goalcontract.Contract()
	if err != nil {
		return err
	}
	method, err := goalcontract.DecideMethod()
	if err != nil {
		return err
	}
	decider, err := method.ImplementQuery(func(_ context.Context, request goalworkflow.Request) (goalworkflow.Decision, error) {
		return decide(request), nil
	})
	if err != nil {
		return err
	}
	return backend.Serve(ctx, backend.Unit{
		Name:          "goals",
		Contributions: map[string]*plugincontract.Capability{contribution: contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{Contributions: map[string][]frame.Implementation{contribution: {decider}}}, nil
		},
	})
}

func main() { backend.Main("goal workflow", run) }

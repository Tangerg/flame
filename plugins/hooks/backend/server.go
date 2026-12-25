package main

import (
	"context"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/runtime/sqlite"
)

const contribution = "hook-provider"

func newUnit(db sqlite.Database) (backend.Unit, error) {
	if !db.Valid() {
		return backend.Unit{}, errors.New("hooks: private command store is required")
	}
	contract, err := hookprovider.Contract()
	if err != nil {
		return backend.Unit{}, err
	}
	read, err := hookprovider.DiscoverMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	execute, err := hookprovider.EvaluateMethod()
	if err != nil {
		return backend.Unit{}, err
	}
	discovery, err := read.ImplementQuery(discover)
	if err != nil {
		return backend.Unit{}, err
	}
	evaluation, err := execute.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, input hookprovider.Evaluation) (hookprovider.Advice, error) {
		return pluginstorage.Perform(ctx, db, invocation, nil, pluginstorage.External[hookprovider.Advice]{
			Accept: func(context.Context) error {
				if err := input.Validate(); err != nil {
					return &frame.Refusal{Code: pluginsdk.InvalidInputCode, Message: err.Error()}
				}
				return nil
			},
			Run: func(ctx context.Context) (pluginstorage.CommandPlan[hookprovider.Advice], error) {
				advice := evaluate(ctx, input)
				// Commands that were stopped have decided nothing.
				if err := errors.Join(frame.ContextError(ctx), advice.Validate()); err != nil {
					return pluginstorage.CommandPlan[hookprovider.Advice]{}, err
				}
				return pluginstorage.NewCommandPlan(advice, nil)
			},
		})
	})
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Name:          "hooks",
		Contributions: map[string]*plugincontract.Capability{contribution: contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contribution: {discovery, evaluation}},
				Receipts:      pluginstorage.Receipts(db),
			}, nil
		},
	}, nil
}

package main

import (
	"context"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/plugins/methods/internal/contract"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func newUnit(c *connector) (backend.Unit, error) {
	methods, err := contract.New()
	if err != nil {
		return backend.Unit{}, err
	}
	capability, err := methods.Capability()
	if err != nil {
		return backend.Unit{}, err
	}
	board, boardErr := humanQuery(methods.Board, c.store.board)
	read, readErr := humanQuery(methods.Read, c.read)
	save, saveErr := humanCommand(c, methods.Save, c.save)
	start, startErr := humanCommand(c, methods.Start, c.begin)
	approve, approveErr := humanCommand(c, methods.Approve, c.approve)
	if err := errors.Join(boardErr, readErr, saveErr, startErr, approveErr); err != nil {
		return backend.Unit{}, err
	}
	implementations := []frame.Implementation{board, read, save, start, approve}
	return backend.Unit{
		Name:          "methods",
		Contributions: map[string]*plugincontract.Capability{contract.Export: capability},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			c.runtime = setup.Runtime
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contract.Export: implementations},
				Receipts:      pluginstorage.Receipts(c.store.db),
				Activate: func(context.Context) error {
					if setup.Runtime == nil {
						return nil
					}
					return setup.Lifetime.Go(setup.Lifetime.Context(), func(ctx context.Context) {
						c.runWorker(ctx, setup, contract.Export)
					})
				},
			}, nil
		},
	}, nil
}

func human(ctx context.Context) error {
	call, found := framecall.InvocationFrom(ctx)
	if !found || call.Origin != extension.Human {
		return refuse("this method operation requires a person")
	}
	return nil
}

func humanQuery[P, R any](method frame.TypedMethod[P, R], query func(context.Context, P) (R, error)) (frame.Implementation, error) {
	return method.ImplementQuery(func(ctx context.Context, input P) (R, error) {
		if err := human(ctx); err != nil {
			var zero R
			return zero, err
		}
		result, err := query(ctx, input)
		return result, pluginsdk.Refuse(err, classify)
	})
}

func humanCommand[P, R any](c *connector, method frame.TypedMethod[P, R], prepare func(context.Context, P, string) (pluginstorage.CommandPlan[R], error)) (frame.Implementation, error) {
	return method.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ P) (R, error) {
		if err := human(ctx); err != nil {
			var zero R
			return zero, err
		}
		id := invocation.CommandID()
		out, err := pluginstorage.Command(ctx, c.store.db, invocation.Member(), id, invocation.Input(), classify, func(ctx context.Context, input P) (pluginstorage.CommandPlan[R], error) {
			return prepare(ctx, input, id)
		})
		if err == nil {
			c.signal()
		}
		return out, err
	})
}

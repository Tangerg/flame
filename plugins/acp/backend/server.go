package main

import (
	"context"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/plugins/acp/internal/contract"
	"github.com/Tangerg/flame/plugins/acp/internal/wire"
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
	agents, agentsErr := methods.Agents.ImplementQuery(func(ctx context.Context, _ wire.AgentsRequest) (wire.AgentsResponse, error) {
		if err := requireHuman(ctx); err != nil {
			return wire.AgentsResponse{}, err
		}
		return c.agents(), nil
	})
	registered, registeredErr := methods.Registered.ImplementQuery(func(ctx context.Context, _ wire.RegisteredRequest) (wire.RegisteredSessions, error) {
		if err := requireHuman(ctx); err != nil {
			return wire.RegisteredSessions{}, err
		}
		return c.registered(ctx)
	})
	list, listErr := methods.List.ImplementQuery(func(ctx context.Context, input wire.ListRequest) (wire.NativeSessions, error) {
		if err := requireHuman(ctx); err != nil {
			return wire.NativeSessions{}, err
		}
		return c.list(ctx, input)
	})
	get, getErr := methods.Get.ImplementQuery(func(ctx context.Context, input wire.SessionRequest) (wire.Session, error) {
		if err := requireHuman(ctx); err != nil {
			return wire.Session{}, err
		}
		return c.get(ctx, input)
	})
	open, openErr := externalCommand(c, methods.Open, true, c.open)
	create, createErr := externalCommand(c, methods.Create, false, c.create)
	prompt, promptErr := localSessionCommand(c, methods.Prompt, c.prompt)
	cancel, cancelErr := localSessionCommand(c, methods.Cancel, c.cancel)
	permission, permissionErr := localSessionCommand(c, methods.Permission, c.answer)
	if err := errors.Join(agentsErr, registeredErr, listErr, getErr, openErr, createErr, promptErr, cancelErr, permissionErr); err != nil {
		return backend.Unit{}, err
	}
	implementations := []frame.Implementation{agents, registered, list, get, open, create, prompt, cancel, permission}
	return backend.Unit{
		Name:          "acp",
		Contributions: map[string]*plugincontract.Capability{contract.Export: capability},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contract.Export: implementations},
				Receipts:      pluginstorage.Receipts(c.db),
				Activate: func(context.Context) error {
					return setup.Lifetime.Go(setup.Lifetime.Context(), func(ctx context.Context) {
						c.followChanges(ctx, setup, setup.Source(contract.Export, capability))
					})
				},
			}, nil
		},
	}, nil
}

func requireHuman(ctx context.Context) error {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found || invocation.Origin != extension.Human {
		return refuse(notAllowed, "native sessions require a direct user action")
	}
	return nil
}

func localSessionCommand[P any](c *connector, method frame.TypedMethod[P, wire.SessionReceipt], decide sessionAction[P]) (frame.Implementation, error) {
	return method.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ P) (wire.SessionReceipt, error) {
		if err := requireHuman(ctx); err != nil {
			return wire.SessionReceipt{}, err
		}
		receipt, err := localCommand(c, ctx, invocation, decide)
		return receipt, pluginsdk.Refuse(err, nil)
	})
}

func externalCommand[P any](c *connector, method frame.TypedMethod[P, wire.SessionReceipt], replayable bool, acquire func(context.Context, P) (acquisition, error)) (frame.Implementation, error) {
	return method.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, input P) (wire.SessionReceipt, error) {
		if err := requireHuman(ctx); err != nil {
			return wire.SessionReceipt{}, err
		}
		receipt, err := externalSession(ctx, c, invocation, input, replayable, acquire)
		return receipt, pluginsdk.Refuse(err, nil)
	})
}

func externalSession[P any](ctx context.Context, c *connector, invocation frame.Invocation, input P, replayable bool, acquire func(context.Context, P) (acquisition, error)) (wire.SessionReceipt, error) {
	c.requests.Lock()
	defer c.requests.Unlock()
	prepared, err := pluginstorage.AdmitCommand[wire.SessionReceipt](ctx, c.db, invocation.Member(), invocation.CommandID(), invocation.Input(), nil)
	if err != nil {
		return wire.SessionReceipt{}, err
	}
	if prepared.Settled() {
		return prepared.Replay()
	}
	if !prepared.NewlyAdmitted() && !replayable {
		return wire.SessionReceipt{}, frame.ErrOutcomeUnknown
	}
	acquired, effectErr := acquire(ctx, input)
	receipt, err := pluginstorage.CompleteExternalCommand(ctx, prepared, nil, func(context.Context) (pluginstorage.CommandPlan[wire.SessionReceipt], error) {
		if effectErr != nil {
			return pluginstorage.CommandPlan[wire.SessionReceipt]{}, effectErr
		}
		return pluginstorage.NewCommandPlan(acquired.session.receipt(), acquired.store)
	})
	if err == nil && acquired.attach != nil {
		acquired.attach()
	}
	return receipt, err
}

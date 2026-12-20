package main

import (
	"context"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/acp"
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
	list, listErr := methods.List.ImplementQuery(func(ctx context.Context, input wire.ListRequest) (wire.Sessions, error) {
		if err := requireHuman(ctx); err != nil {
			return wire.Sessions{}, err
		}
		sessions, err := c.list(ctx, input)
		return sessions, pluginsdk.Refuse(err, classify)
	})
	get, getErr := methods.Get.ImplementQuery(func(ctx context.Context, input wire.SessionRequest) (wire.Session, error) {
		if err := requireHuman(ctx); err != nil {
			return wire.Session{}, err
		}
		value, err := c.get(ctx, input)
		return value.Session, pluginsdk.Refuse(err, classify)
	})
	open, openErr := externalCommand(c, methods.Open, true, func(ctx context.Context, input wire.OpenRequest) (nativeCreation, error) {
		value, err := c.open(ctx, input)
		return nativeCreation{nativeSession: value}, err
	})
	create, createErr := externalCommand(c, methods.Create, false, c.create)
	prompt, promptErr := localSessionCommand(c, methods.Prompt, c.prompt)
	cancel, cancelErr := localSessionCommand(c, methods.Cancel, c.cancel)
	permission, permissionErr := localSessionCommand(c, methods.Permission, c.answer)
	if err := errors.Join(agentsErr, listErr, getErr, openErr, createErr, promptErr, cancelErr, permissionErr); err != nil {
		return backend.Unit{}, err
	}
	implementations := []frame.Implementation{agents, list, get, open, create, prompt, cancel, permission}
	return backend.Unit{
		Name:          "acp",
		Contributions: map[string]*plugincontract.Capability{contract.Export: capability},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{contract.Export: implementations},
				Receipts:      pluginstorage.Receipts(c.db),
				Activate: func(context.Context) error {
					if setup.Runtime == nil {
						return nil
					}
					return setup.Lifetime.Go(setup.Lifetime.Context(), func(ctx context.Context) {
						c.announceChanges(ctx, setup, setup.Source(contract.Export, capability))
					})
				},
			}, nil
		},
	}, nil
}

func requireHuman(ctx context.Context) error {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found || invocation.Origin != extension.Human {
		return refuse("native sessions require a direct user action")
	}
	return nil
}

func localSessionCommand[P any](c *connector, method frame.TypedMethod[P, wire.Session], prepare sessionAction[P]) (frame.Implementation, error) {
	return method.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, _ P) (wire.Session, error) {
		if err := requireHuman(ctx); err != nil {
			return wire.Session{}, err
		}
		session, err := localCommand(c, ctx, invocation, prepare)
		return session, pluginsdk.Refuse(err, classify)
	})
}

func externalCommand[P any](c *connector, method frame.TypedMethod[P, wire.Session], replayable bool, dispatch func(context.Context, P) (nativeCreation, error)) (frame.Implementation, error) {
	return method.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, input P) (wire.Session, error) {
		if err := requireHuman(ctx); err != nil {
			return wire.Session{}, err
		}
		session, err := externalSession(ctx, c, invocation, input, replayable, dispatch)
		return session, pluginsdk.Refuse(err, classify)
	})
}

func externalSession[P any](ctx context.Context, c *connector, invocation frame.Invocation, input P, replayable bool, dispatch func(context.Context, P) (nativeCreation, error)) (wire.Session, error) {
	c.actions.Lock()
	defer c.actions.Unlock()
	prepared, err := pluginstorage.AdmitCommand[wire.Session](ctx, c.db, invocation.Member(), invocation.CommandID(), invocation.Input(), nil)
	if err != nil {
		return wire.Session{}, err
	}
	if prepared.Settled() {
		return prepared.Replay()
	}
	if !prepared.NewlyAdmitted() && !replayable {
		return wire.Session{}, frame.ErrOutcomeUnknown
	}
	result, effectErr := dispatch(ctx, input)
	value, err := pluginstorage.CompleteExternalCommand(ctx, prepared, classify, func(context.Context) (pluginstorage.CommandPlan[wire.Session], error) {
		if effectErr != nil {
			return pluginstorage.CommandPlan[wire.Session]{}, effectErr
		}
		if result.link == nil {
			return pluginstorage.NewCommandPlan(result.Session, nil)
		}
		return pluginstorage.NewCommandPlan(result.Session, func(tx context.Context) error {
			return c.registerSession(tx, result.nativeSession)
		})
	})
	if err == nil && result.handle != nil {
		c.mu.Lock()
		result.link.bound[result.handle.ID()] = &attachedSession{
			id: value.ID, handle: result.handle, permissions: make(map[string]chan acp.RequestPermissionOutcome),
		}
		c.mu.Unlock()
	}
	return value, err
}

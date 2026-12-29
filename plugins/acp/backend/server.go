package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/plugins/acp/internal/contract"
	"github.com/Tangerg/flame/plugins/acp/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func newUnit(data string, profiles map[string]agentProfile) (backend.Unit, error) {
	methods, err := contract.New()
	if err != nil {
		return backend.Unit{}, err
	}
	capability, err := methods.Capability()
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{contract.Export: capability},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			c, err := openConnector(ctx, data, profiles, setup)
			if err != nil {
				return backend.Prepared{}, err
			}
			if _, err := setup.Lifetime.Cleanup("ACP sessions", c.close); err != nil {
				return backend.Prepared{}, errors.Join(err, c.close())
			}
			implementations, err := c.implement(methods)
			if err != nil {
				return backend.Prepared{}, err
			}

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

func (c *connector) implement(methods contract.Methods) ([]frame.Implementation, error) {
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
	open, openErr := sessionCommand(methods.Open, c.openSession)
	create, createErr := sessionCommand(methods.Create, c.createSession)
	prompt, promptErr := sessionCommand(methods.Prompt, c.prompt)
	cancel, cancelErr := sessionCommand(methods.Cancel, c.cancel)
	permission, permissionErr := sessionCommand(methods.Permission, c.answer)
	if err := errors.Join(agentsErr, registeredErr, listErr, getErr, openErr, createErr, promptErr, cancelErr, permissionErr); err != nil {
		return nil, err
	}
	return []frame.Implementation{agents, registered, list, get, open, create, prompt, cancel, permission}, nil
}

func requireHuman(ctx context.Context) error {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found || invocation.Origin != extension.Human {
		return refuse(notAllowed, "native sessions require a direct user action")
	}
	return nil
}

type sessionAction[P any] func(context.Context, frame.Invocation, P) (wire.SessionReceipt, error)

func sessionCommand[P any](method frame.TypedMethod[P, wire.SessionReceipt], run sessionAction[P]) (frame.Implementation, error) {
	return method.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, input P) (wire.SessionReceipt, error) {
		if err := requireHuman(ctx); err != nil {
			return wire.SessionReceipt{}, err
		}
		return run(ctx, invocation, input)
	})
}

// openSession reopens what the agent already has, so a repeated or interrupted
// one changes nothing.
func (c *connector) openSession(ctx context.Context, invocation frame.Invocation, input wire.OpenRequest) (wire.SessionReceipt, error) {
	c.requests.Lock()
	defer c.requests.Unlock()
	return pluginstorage.InvokeAfter(ctx, c.db, invocation, nil, func(ctx context.Context) (nativeSession, error) {
		return c.open(ctx, input)
	}, func(_ context.Context, opened nativeSession) (pluginstorage.CommandPlan[wire.SessionReceipt], error) {
		return pluginstorage.NewCommandPlan(opened.receipt(), nil)
	})
}

func (c *connector) createSession(ctx context.Context, invocation frame.Invocation, input wire.CreateRequest) (wire.SessionReceipt, error) {
	c.requests.Lock()
	defer c.requests.Unlock()
	return pluginstorage.Once(ctx, c.db, invocation, func(ctx context.Context) (wire.SessionReceipt, error) {
		if err := checkPrompt(input.Text); err != nil {
			return wire.SessionReceipt{}, err
		}
		root, err := c.resolve(ctx, input.Locator)
		if err != nil {
			return wire.SessionReceipt{}, err
		}
		link, err := c.connect(ctx, agentID(input.AgentID), root, "")
		if err != nil {
			return wire.SessionReceipt{}, err
		}
		var created creation
		receipt, err := pluginstorage.Perform(ctx, c.db, invocation, nil, pluginstorage.External[wire.SessionReceipt]{
			Run: func(ctx context.Context) (_ pluginstorage.CommandPlan[wire.SessionReceipt], err error) {
				if created, err = c.create(ctx, link, input.Text); err != nil {
					return pluginstorage.CommandPlan[wire.SessionReceipt]{}, err
				}
				return pluginstorage.NewCommandPlan(created.session.receipt(), created.store)
			},
		})
		if err == nil && created.attach != nil {
			created.attach()
		}
		return receipt, err
	})
}

type transition func(nativeSession, *attachedSession) (decision, error)

// Resolve the immutable origin outside the transaction and the live session lock.
// An old command needs only its receipt, even if the folder has since changed.
func (c *connector) inWorkspace(ctx context.Context, command frame.Invocation, id string, decide transition) (wire.SessionReceipt, error) {
	return pluginstorage.Once(ctx, c.db, command, func(ctx context.Context) (wire.SessionReceipt, error) {
		original, err := c.stored(ctx, id)
		if err != nil {
			return wire.SessionReceipt{}, err
		}
		if _, err := c.originalRoot(ctx, original.WorkspaceID); err != nil {
			return wire.SessionReceipt{}, err
		}
		return c.changeSession(ctx, command, id, decide)
	})
}

// Publish an effect after the decision is durable, before another reader can
// see the session without the effect.
func (c *connector) changeSession(ctx context.Context, command frame.Invocation, id string, decide transition) (wire.SessionReceipt, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saveReportsLocked(ctx)
	var effect func()
	receipt, err := pluginstorage.Invoke(ctx, c.db, command, nil, func(ctx context.Context) (pluginstorage.CommandPlan[wire.SessionReceipt], error) {
		value, _, bound, err := c.currentLocked(ctx, id)
		if err != nil {
			return pluginstorage.CommandPlan[wire.SessionReceipt]{}, err
		}
		decided, err := decide(value, bound)
		if err != nil {
			return pluginstorage.CommandPlan[wire.SessionReceipt]{}, err
		}
		effect = decided.effect
		return pluginstorage.NewCommandPlan(decided.session.receipt(), func(ctx context.Context) error {
			if err := c.saveState(ctx, decided.session); err != nil {
				return err
			}
			return c.record(ctx, decided.session.ID, decided.observed...)
		})
	})
	if err == nil && effect != nil {
		effect()
	}
	return receipt, err
}

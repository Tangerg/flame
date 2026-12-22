package plugins

import (
	"context"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"

	framehost "github.com/Tangerg/frame/runtime/host"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

// The provider can attest the original decision after authority to read the
// body has ended. A nil reply carries no output or refusal diagnostics.
type CommandReceipt struct {
	Phase plugin.CommandPhase
	Reply *CommandReply
}

type CommandReply struct {
	Output  framevalue.JSON
	Refusal error
}

type CommandStore interface {
	SuccessfulIDs(context.Context, string) ([]string, error)
	Get(context.Context, string) (*plugin.Command, bool, error)
	Save(context.Context, *plugin.Command, operation.Reply[struct{}]) error
}

type Commands struct {
	store     CommandStore
	admission framehost.Admission
}

func NewCommands(store CommandStore, admission framehost.Admission) (*Commands, error) {
	if lo.IsNil(store) || !admission.Valid() {
		return nil, errors.New("plugins: command store and admission are required")
	}
	return &Commands{store: store, admission: admission}, nil
}

func (c *Commands) Get(ctx context.Context, id string) (*plugin.Command, error) {
	command, err := c.authorized(ctx, id)
	if err != nil {
		return nil, err
	}
	switch command.Snapshot().Phase {
	case plugin.CommandPrepared:
		return nil, plugin.ErrCommandUnconfirmed
	case plugin.CommandRetired:
		return nil, plugin.ErrCommandRetired
	}
	return command, nil
}

func (c *Commands) Captured(ctx context.Context, id, method string) (plugin.CommandBinding, error) {
	command, err := c.authorized(ctx, id)
	if err != nil {
		return plugin.CommandBinding{}, err
	}
	record := command.Snapshot()
	if record.Phase == plugin.CommandRetired {
		return plugin.CommandBinding{}, plugin.ErrCommandRetired
	}
	if record.Method != method {
		return plugin.CommandBinding{}, frame.ErrConflict
	}
	return record, nil
}

func (c *Commands) authorized(ctx context.Context, id string) (*plugin.Command, error) {
	command, found, err := c.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, plugin.ErrNotFound
	}
	// A backend calls its collaborators through its own Frame imports, never
	// through Runtime, so it cannot reach another contribution's commands.
	if _, managed := operation.ActorFrom(ctx); managed && command.HasBinding() {
		return nil, plugin.ErrInvalid
	}
	return command, nil
}

func (c *Commands) Retire(ctx context.Context, id string, receipt operation.Reply[struct{}]) error {
	return c.admission.Admit(ctx, func(ctx context.Context) error {
		command, err := c.authorized(ctx, id)
		if errors.Is(err, plugin.ErrNotFound) {
			command, err = plugin.NewUnboundRetirement(id)
			if err != nil {
				return err
			}
			return c.store.Save(ctx, command, receipt)
		}
		if err != nil {
			return err
		}
		if err := command.Retire(); err != nil {
			return err
		}
		return c.store.Save(ctx, command, receipt)
	})
}

func (c *Commands) RestoreInvocation(ctx context.Context, invocation framecall.Invocation) (context.Context, error) {
	if err := extension.ValidateInvocation(invocation); err != nil {
		return nil, err
	}
	actor, found := operation.ActorFrom(ctx)
	if !found {
		return nil, plugin.ErrCommandConflict
	}
	command, found, err := c.store.Get(ctx, invocation.ID)
	if err != nil {
		return nil, err
	}
	if found {
		record := command.Snapshot()
		if record.Invocation != invocation || record.Provider.InstallationID != actor.InstallationID() || record.Provider.Digest != actor.Release() || record.Server != actor.Server() || !record.Phase.WasDispatched() {
			return nil, plugin.ErrCommandConflict
		}
	} else if invocation.Origin != extension.Automatic || invocation.Parent != "" || invocation.Target.Scope != extension.ScopeInstallation || invocation.Target.Reference != actor.InstallationID().String() {
		return nil, plugin.ErrCommandConflict
	}
	return operation.Adopt(ctx, invocation.ID, invocation.Origin, invocation.Parent), nil
}

func (c *Commands) Find(ctx context.Context, id, method string, input framevalue.JSON) (*plugin.Command, bool, error) {
	command, found, err := c.store.Get(ctx, id)
	if err == nil && found {
		if err := command.AdmitReplay(method, input); err != nil {
			return nil, false, err
		}
	}
	return command, found, err
}

type CommandAdmission struct {
	Binding    ContributionBinding
	Activation plugin.Activation
}

func (c *Commands) Bind(ctx context.Context, id, method string, input framevalue.JSON, resolve func(context.Context) (CommandAdmission, error), capture func(identity.InstallationID) (framecall.Invocation, error)) (*plugin.Command, error) {
	var command *plugin.Command
	err := c.admission.Admit(ctx, func(ctx context.Context) error {
		previous, found, err := c.Find(ctx, id, method, input)
		if err != nil {
			return err
		}
		if found {
			command = previous
			return nil
		}
		admitted, err := resolve(ctx)
		if err != nil {
			return err
		}
		if capture == nil {
			return plugin.ErrInvalid
		}
		binding := admitted.Binding
		invocation, err := capture(binding.InstallationID())
		if err != nil {
			return err
		}
		command, err = plugin.NewCommand(plugin.CommandBinding{ID: id, Method: method, Input: input, Contract: binding.Contract, Contribution: binding.ContributionID, Provider: binding.Dependency(), Activation: admitted.Activation, Server: binding.ServerID().Name(), Invocation: invocation})
		if err != nil {
			return err
		}
		return c.store.Save(ctx, command, operation.DirectReply(new(struct{})))
	})
	return command, err
}

func (c *Commands) Dispatch(ctx context.Context, id string, admit func(context.Context, plugin.CommandBinding) error) (plugin.CommandBinding, error) {
	return c.transition(ctx, id, func(ctx context.Context, command *plugin.Command) error {
		record := command.Snapshot()
		if err := command.Dispatch(); err != nil {
			return err
		}
		return admit(ctx, record)
	})
}

func (c *Commands) Observe(ctx context.Context, id string, outcome plugin.CommandPhase) (plugin.CommandBinding, error) {
	return c.transition(ctx, id, func(_ context.Context, command *plugin.Command) error {
		return command.Observe(outcome)
	})
}

func (c *Commands) transition(ctx context.Context, id string, apply func(context.Context, *plugin.Command) error) (plugin.CommandBinding, error) {
	var updated *plugin.Command
	err := c.admission.Admit(ctx, func(ctx context.Context) error {
		command, found, err := c.store.Get(ctx, id)
		if err != nil {
			return err
		}
		if !found {
			return plugin.ErrNotFound
		}
		if err := apply(ctx, command); err != nil {
			return err
		}
		updated = command
		return c.store.Save(ctx, command, operation.DirectReply(new(struct{})))
	})
	if err != nil {
		return plugin.CommandBinding{}, err
	}
	return updated.Snapshot(), nil
}

func (c *Commands) Succeeded(ctx context.Context, method string) ([]plugin.CommandBinding, error) {
	if _, managed := operation.ActorFrom(ctx); managed {
		return nil, plugin.ErrInvalid
	}
	ids, err := c.store.SuccessfulIDs(ctx, method)
	if err != nil {
		return nil, err
	}
	out := make([]plugin.CommandBinding, 0, len(ids))
	for _, id := range ids {
		record, err := c.Captured(ctx, id, method)
		if err != nil {
			return nil, err
		}
		if record.Phase != plugin.CommandSucceeded {
			return nil, plugin.ErrInvalid
		}
		out = append(out, record)
	}
	return out, nil
}

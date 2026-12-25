package plugins

import (
	"context"
	"errors"
	"fmt"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

// CommandEnd is how a command ended: with its output, or with the failure its
// plugin settled on.
type CommandEnd struct {
	Output  framevalue.JSON
	Failure error
}

func (e CommandEnd) Result() (framevalue.JSON, error) { return e.Output, e.Failure }

// Under checks an output that a receipt retained against the method's contract.
func (e CommandEnd) Under(method frame.Method) CommandEnd {
	if e.Failure != nil {
		return e
	}
	if err := method.ValidateOutput(e.Output); err != nil {
		return CommandEnd{Failure: fmt.Errorf("%w: the plugin answered outside its contract: %w", frame.ErrOutcomeUnknown, err)}
	}
	return e
}

// Phase stays dispatched for a command that ended without anyone knowing
// whether it took effect.
func (e CommandEnd) Phase() plugin.CommandPhase {
	switch {
	case e.Failure == nil:
		return plugin.CommandSucceeded
	case errors.Is(e.Failure, frame.ErrOutcomeUnknown):
		return plugin.CommandDispatched
	default:
		return plugin.CommandFailed
	}
}

// CommandReceipt carries no End when Runtime knows the phase but can no longer
// read what the plugin answered.
type CommandReceipt struct {
	Phase plugin.CommandPhase
	End   *CommandEnd
}

type CommandStore interface {
	Get(context.Context, string) (*plugin.Command, bool, error)
	// Add takes the command's identity together with the public key that named it.
	Add(context.Context, *plugin.Command) error
	Save(context.Context, *plugin.Command) error
}

// Commands records which commands Runtime sent. Its transactions are also
// Frame's admissions, so a source validated in one is still current when the
// command commits.
type Commands struct {
	store    CommandStore
	transact func(context.Context, func(context.Context) error) error
}

func NewCommands(store CommandStore, transact func(context.Context, func(context.Context) error) error) (*Commands, error) {
	if lo.IsNil(store) || transact == nil {
		return nil, errors.New("plugins: command store and transactions are required")
	}
	return &Commands{store: store, transact: transact}, nil
}

func (c *Commands) Get(ctx context.Context, id string) (plugin.CommandRecord, error) {
	command, err := c.authorized(ctx, id)
	if err != nil {
		return plugin.CommandRecord{}, err
	}
	if command.Retired() {
		return plugin.CommandRecord{}, plugin.ErrCommandRetired
	}
	return command.Snapshot(), nil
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
	if _, managed := operation.ActorFrom(ctx); managed && !command.Retired() {
		return nil, plugin.ErrInvalid
	}
	return command, nil
}

// Retire takes the identity of a command that never arrived, so that a late
// delivery finds it taken.
func (c *Commands) Retire(ctx context.Context, id string, reply operation.Reply[struct{}]) error {
	return c.transact(ctx, func(tx context.Context) error {
		return reply(tx, func(tx context.Context) (struct{}, error) {
			command, err := c.authorized(tx, id)
			if err == nil {
				return struct{}{}, command.Retire()
			}
			if !errors.Is(err, plugin.ErrNotFound) {
				return struct{}{}, err
			}
			retirement, err := plugin.NewRetirement(id)
			if err != nil {
				return struct{}{}, err
			}
			return struct{}{}, c.store.Add(tx, retirement)
		})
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
		// The current release of an installation continues what an earlier one accepted.
		record := command.Snapshot()
		if command.Retired() || record.Invocation != invocation || record.Source.Installation != actor.InstallationID() || record.Server != actor.Server() {
			return nil, plugin.ErrCommandConflict
		}
	} else if invocation.Origin != extension.Automatic || invocation.Parent != "" || invocation.Target.Scope != extension.ScopeInstallation || invocation.Target.Reference != actor.InstallationID().String() {
		return nil, plugin.ErrCommandConflict
	}
	return operation.Adopt(ctx, invocation.ID, invocation.Origin, invocation.Parent), nil
}

func (c *Commands) Find(ctx context.Context, id, method string, input framevalue.JSON) (plugin.CommandRecord, bool, error) {
	command, found, err := c.store.Get(ctx, id)
	if err != nil || !found {
		return plugin.CommandRecord{}, false, err
	}
	if err := command.AdmitReplay(method, input); err != nil {
		return plugin.CommandRecord{}, false, err
	}
	return command.Snapshot(), true, nil
}

// Accept records the command that admit validates, or returns the one that
// already took the identity. Only the caller whose command it recorded may
// send it.
func (c *Commands) Accept(ctx context.Context, id, method string, input framevalue.JSON, admit func(context.Context) (*plugin.Command, error)) (record plugin.CommandRecord, accepted bool, err error) {
	err = c.transact(ctx, func(tx context.Context) error {
		previous, found, err := c.Find(tx, id, method, input)
		if err != nil || found {
			record = previous
			return err
		}
		command, err := admit(tx)
		if err != nil {
			return err
		}
		record, accepted = command.Snapshot(), true
		return c.store.Add(tx, command)
	})
	if err != nil {
		return plugin.CommandRecord{}, false, err
	}
	return record, accepted, nil
}

func (c *Commands) Observe(ctx context.Context, id string, end plugin.CommandPhase) error {
	return c.transact(ctx, func(tx context.Context) error {
		command, found, err := c.store.Get(tx, id)
		if err != nil {
			return err
		}
		if !found {
			return plugin.ErrNotFound
		}
		if err := command.Observe(end); err != nil {
			return err
		}
		return c.store.Save(tx, command)
	})
}

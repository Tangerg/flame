package mcp

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// WithdrawInstallation disconnects the servers when their Connector is the
// changed installation.
func (c *Coordinator) WithdrawInstallation(ctx context.Context, changed identity.InstallationID) error {
	affected, err := c.connector.Selected(ctx, changed)
	if err == nil && !affected {
		return nil
	}
	return errors.Join(err, c.withdraw())
}

// ReconcileInstallation connects them again from the directory of the changed
// Connector.
func (c *Coordinator) ReconcileInstallation(ctx context.Context, changed identity.InstallationID) error {
	affected, err := c.connector.Selected(ctx, changed)
	if err != nil || !affected {
		return err
	}
	return c.reconcile(ctx)
}

func (c *Coordinator) Restore(ctx context.Context, ready <-chan struct{}) {
	c.tasks.StartLinked(ctx, func(ctx context.Context) {
		select {
		case <-ctx.Done():
			return
		case <-ready:
		}
		if err := c.restoreCommands(ctx); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "mcp: earlier commands could not be settled", telemetry.Error(err))
		}
		if err := c.reconcile(ctx); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "mcp: the server directory could not be restored", telemetry.Error(err))
		}
		c.connector.RunAuthorizationDelivery(ctx)
	})
}

func (c *Coordinator) restoreCommands(ctx context.Context) error {
	write, err := c.beginMutation(ctx)
	if err != nil {
		return err
	}
	defer write.close()
	return c.connector.RestoreCommands(write.ownerCtx)
}

func (c *Coordinator) ApplyConnectorSelection(ctx context.Context, commit func(context.Context) (bool, error)) error {
	write, err := c.beginMutation(ctx)
	if err != nil {
		return err
	}
	defer write.close()
	changed, err := commit(write.requestCtx)
	if err != nil || !changed {
		return err
	}
	if err := c.withdraw(); err != nil {
		slog.ErrorContext(write.ownerCtx, "mcp: withdraw the previous connector", telemetry.Error(err))
	}
	write.unlock()
	if err := c.reconcile(write.ownerCtx); err != nil {
		slog.ErrorContext(write.ownerCtx, "mcp: reconcile the selected connector", telemetry.Error(err))
	}
	return nil
}

func (c *Coordinator) withdraw() error {
	c.connector.Invalidate()
	var err error
	for _, status := range c.connections.Statuses() {
		err = errors.Join(err, c.connections.Detach(status.Server))
	}
	return err
}

func (c *Coordinator) reconcile(ctx context.Context) error {
	definitions, err := c.connector.List(ctx)
	if err != nil {
		// Readers must discard the withdrawn directory even if its replacement is unavailable.
		c.invalidations.Notify(invalidation.ForMCP())
		return err
	}
	write, err := c.beginMutation(ctx)
	if err != nil {
		return err
	}
	defer write.close()
	var result error
	start := make(chan struct{})
	defer close(start)
	listed := make([]mcpserver.Name, 0, len(definitions))
	for _, definition := range definitions {
		name := definition.Name
		listed = append(listed, name)
		// A newer directory command may have replaced the configuration before this reconcile.
		server, found, err := c.connector.Get(write.ownerCtx, name)
		switch {
		case err != nil:
			result = errors.Join(result, err, c.connections.Refuse(write.ownerCtx, name, mcpserver.FailureConfiguration))
		case found:
			result = errors.Join(result, c.realizeServer(write.ownerCtx, server, start))
		default:
			result = errors.Join(result, c.connections.Detach(name))
		}
	}
	c.connections.ConfirmDirectory()
	write.unlock()
	// An empty restored directory resolves pending bindings too. The earlier
	// connector notification can arrive before recovery may inspect the directory.
	c.invalidations.Notify(invalidation.ForMCP(listed...))
	return result
}

package mcp

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

// WithdrawInstallation disconnects the external servers when the Connector that
// owns their directory is one of the changed servers of an installation.
func (c *Coordinator) WithdrawInstallation(ctx context.Context, changed []mcpserver.ID) error {
	affected, err := c.external.Affected(ctx, changed)
	if err == nil && !affected {
		return nil
	}
	return errors.Join(err, c.withdrawExternal())
}

// ReconcileInstallation connects them again from the directory of the changed
// Connector.
func (c *Coordinator) ReconcileInstallation(ctx context.Context, changed []mcpserver.ID) error {
	affected, err := c.external.Affected(ctx, changed)
	if err != nil || !affected {
		return err
	}
	return c.reconcileExternal(ctx)
}

func (c *Coordinator) RestoreExternal(ctx context.Context, ready <-chan struct{}) {
	c.tasks.StartLinked(ctx, func(ctx context.Context) {
		select {
		case <-ctx.Done():
			return
		case <-ready:
		}
		if err := c.restoreExternalCommands(ctx); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "external MCP commands could not be settled", telemetry.Error(err))
		}
		if err := c.reconcileExternal(ctx); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "external MCP directory could not be restored", telemetry.Error(err))
		}
		c.external.RunAuthorizationDelivery(ctx)
	})
}

func (c *Coordinator) restoreExternalCommands(ctx context.Context) error {
	write, err := c.beginMutation(ctx)
	if err != nil {
		return err
	}
	defer write.close()
	return c.external.RestoreCommands(write.ownerCtx)
}

func (c *Coordinator) ApplyExternalSelection(ctx context.Context, commit func(context.Context) (bool, error)) error {
	write, err := c.beginMutation(ctx)
	if err != nil {
		return err
	}
	defer write.close()
	changed, err := commit(write.requestCtx)
	if err != nil || !changed {
		return err
	}
	if err := c.withdrawExternal(); err != nil {
		slog.ErrorContext(write.ownerCtx, "mcp: withdraw the previous connector", telemetry.Error(err))
	}
	write.unlock()
	if err := c.reconcileExternal(write.ownerCtx); err != nil {
		slog.ErrorContext(write.ownerCtx, "mcp: reconcile the selected connector", telemetry.Error(err))
	}
	return nil
}

func (c *Coordinator) withdrawExternal() error {
	c.external.Invalidate()
	var err error
	for _, s := range c.connections.Statuses() {
		if s.Server.Origin().Kind() == mcpserver.OriginUser {
			err = errors.Join(err, c.connections.Detach(s.Server))
		}
	}
	return err
}

func (c *Coordinator) reconcileExternal(ctx context.Context) error {
	definitions, err := c.external.List(ctx)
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
	listed := make([]mcpserver.ID, 0, len(definitions))
	for _, definition := range definitions {
		id := definition.ID()
		listed = append(listed, id)
		// A newer directory command may have replaced the configuration before this reconcile.
		server, found, err := c.registry.Definition(write.ownerCtx, id)
		switch {
		case err != nil:
			result = errors.Join(result, err, c.connections.Refuse(write.ownerCtx, id, mcpserver.FailureConfiguration))
		case found:
			result = errors.Join(result, c.realizeServer(write.ownerCtx, server, start))
		default:
			result = errors.Join(result, c.connections.Detach(id))
		}
	}
	c.connections.ConfirmExternalDirectory()
	write.unlock()
	// An empty restored directory resolves pending bindings too. The earlier
	// connector notification can arrive before recovery may inspect the directory.
	c.invalidations.Notify(invalidation.ForMCP(listed...))
	return result
}

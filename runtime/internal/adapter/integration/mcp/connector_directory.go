package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	frame "github.com/Tangerg/frame/sdk/go"

	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func (c *Connector) Save(ctx context.Context, server mcpserver.Server, submission operation.WorkflowSubmission) (*mcpapp.DirectorySettlement, error) {
	return c.change(ctx, server, &server, submission)
}

func (c *Connector) Remove(ctx context.Context, server mcpserver.Server, submission operation.WorkflowSubmission) (*mcpapp.DirectorySettlement, error) {
	return c.change(ctx, server, nil, submission)
}

func (c *Connector) change(ctx context.Context, server mcpserver.Server, replacement *mcpserver.Server, submission operation.WorkflowSubmission) (settle *mcpapp.DirectorySettlement, err error) {
	u, err := c.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if settle == nil {
			err = errors.Join(err, u.lease.Close())
		}
	}()
	if server.DirectoryRevision != "" && server.Connector != u.source.Installation {
		return nil, plugin.ErrStale
	}
	if replacement != nil && (server.DirectoryRevision == "" || replacement.Enabled) {
		candidate := *replacement
		candidate.Connector = u.source.Installation
		if err := candidate.CheckSecrets(); err != nil {
			return nil, err
		}
	}
	invocation, err := u.invocation(operation.Start(ctx, extension.Automatic, c.methods.Change.Method().Name(), ""))
	if err != nil {
		return nil, err
	}
	input := mcpconnector.Change{Name: server.Name.String(), Expected: server.DirectoryRevision}
	if replacement != nil {
		input.Replacement = &mcpconnector.Settings{
			Description: replacement.Description, Enabled: replacement.Enabled,
			HandshakeMS: replacement.HandshakeMS,
		}
	}
	pending, err := c.vault.PrepareDirectoryChange(ctx, mcpapp.PendingDirectoryChange{
		Intent: mcpapp.DirectoryIntent{Connector: u.source.Choice(), Invocation: invocation, Change: input}, Receipt: submission.Receipt,
	}, replacement)
	if err != nil {
		return nil, err
	}
	return c.settleDirectory(submission.Dispatch(), u, pending)
}

func (c *Connector) RecoverDirectoryChange(ctx context.Context, receipt operation.ReplayClaim) (*mcpapp.DirectorySettlement, error) {
	pending, found, err := c.vault.PendingDirectoryChange(ctx, receipt)
	if err != nil || !found {
		return nil, err
	}
	return c.resumeDirectoryChange(ctx, pending)
}

func (c *Connector) restoreDirectoryChanges(ctx context.Context) error {
	pending, err := c.vault.PendingDirectoryChanges(ctx)
	if err != nil {
		return err
	}
	var result error
	for _, change := range pending {
		settlement, err := c.resumeDirectoryChange(ctx, change)
		if err == nil {
			err = settlement.Complete(ctx)
		}
		if err != nil {
			result = errors.Join(result, fmt.Errorf("mcp: settle directory change for %q: %w", change.Intent.Change.Name, err))
		}
	}
	return result
}

func (c *Connector) resumeDirectoryChange(ctx context.Context, pending mcpapp.PendingDirectoryChange) (settle *mcpapp.DirectorySettlement, err error) {
	u, err := c.acquireOriginal(ctx, pending.Intent.Connector)
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	defer func() {
		if settle == nil {
			err = errors.Join(err, u.lease.Close())
		}
	}()
	return c.settleDirectory(ctx, u, pending)
}

func (c *Connector) settleDirectory(ctx context.Context, u *connectorUse, pending mcpapp.PendingDirectoryChange) (*mcpapp.DirectorySettlement, error) {
	intent := pending.Intent
	command, err := bindConnectorCommand(u, intent.Connector, intent.Invocation, c.methods.Change)
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	decision, err := command.Call(ctx, intent.Change)
	if err != nil && !backendadapter.Stated(err) {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	refusal := err
	removed, deleted := decision.Removal()
	switch {
	case refusal != nil:
	case intent.Change.Replacement == nil && deleted:
	case intent.Change.Replacement != nil && decision.Revision() != "":
	case decision == mcpconnector.Busy:
		refusal = mcpapp.ErrServerBusy
	case decision == mcpconnector.Conflict:
		refusal = mcpapp.ErrDirectoryRevisionConflict
		if intent.Change.Expected == "" {
			refusal = mcpapp.ErrServerAlreadyExists
		}
	default:
		refusal = mcpapp.ErrInvalidServerConfiguration
	}
	name, err := mcpserver.ParseName(intent.Change.Name)
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	result := mcpapp.DirectoryResult{Name: name, RemovedAt: removed}
	if refusal == nil && intent.Change.Replacement != nil {
		granted, err := c.materialize(ctx, u, mcpconnector.Entry{Name: name.String(), Revision: decision.Revision(), Settings: *intent.Change.Replacement})
		if err != nil {
			return nil, errors.Join(operation.ErrOutcomePending, err)
		}
		result.Saved = new(mcpapp.AcceptedServer(granted))
	}
	return &mcpapp.DirectorySettlement{
		Connector: u.source.Installation, Name: name, Refusal: refusal,
		Complete: func(ctx context.Context) error {
			defer func() {
				if err := u.lease.Close(); err != nil {
					slog.ErrorContext(ctx, "mcp: release directory connector", telemetry.MCPServer(name.String()), telemetry.Error(err))
				}
			}()
			payload, err := c.receipts.Directory(result, refusal)
			if err != nil {
				return errors.Join(operation.ErrOutcomePending, err)
			}
			if err := c.vault.CompleteDirectoryChange(ctx, pending, refusal == nil, payload); err != nil {
				return errors.Join(operation.ErrOutcomePending, err)
			}
			return nil
		},
	}, nil
}

// connectorCommand is a command under its original invocation. The connector
// commits its directory and receipt together, so a repeated Call is answered
// with the first decision.
type connectorCommand[P, R any] struct {
	use        *connectorUse
	invocation framecall.Invocation
	method     frame.TypedMethod[P, R]
}

func bindConnectorCommand[P, R any](u *connectorUse, connector plugin.BindingChoice, invocation framecall.Invocation, method frame.TypedMethod[P, R]) (connectorCommand[P, R], error) {
	if connector != u.source.Choice() {
		return connectorCommand[P, R]{}, plugin.ErrStale
	}
	return connectorCommand[P, R]{use: u, invocation: invocation, method: method}, nil
}

func (c connectorCommand[P, R]) Call(ctx context.Context, input P) (R, error) {
	ctx, err := framecall.WithInvocation(ctx, c.invocation)
	if err != nil {
		var zero R
		return zero, err
	}
	return backendadapter.Command(ctx, c.use.lease, c.use.source.Contribution, c.method, input)
}

// End learns how the command ended without sending it.
func (c connectorCommand[P, R]) End(ctx context.Context, input P) (R, error) {
	ctx, err := framecall.WithInvocation(ctx, c.invocation)
	if err != nil {
		var zero R
		return zero, err
	}
	return backendadapter.End(ctx, c.use.lease, c.method, input)
}

func (c *Connector) verifyGrant(ctx context.Context, u *connectorUse, intent mcpapp.DirectoryIntent, token, revision string) error {
	if intent.Change.Replacement == nil || intent.Change.Replacement.LaunchGrant != token {
		return mcpapp.ErrInvalidServerConfiguration
	}
	command, err := bindConnectorCommand(u, intent.Connector, intent.Invocation, c.methods.Change)
	if err != nil {
		return err
	}
	decision, err := command.End(ctx, intent.Change)
	if err != nil && !backendadapter.Stated(err) {
		return err
	}
	if err != nil || decision.Revision() != revision {
		return mcpapp.ErrInvalidServerConfiguration
	}
	return nil
}

package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/extension"
	wire "github.com/Tangerg/flame/sdk/go/mcpconnector"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func (c *ExternalConnector) Save(ctx context.Context, server mcpserver.Server, submission operation.WorkflowSubmission) (*mcpapp.DirectorySettlement, error) {
	return c.change(ctx, server, &server, submission)
}

func (c *ExternalConnector) Remove(ctx context.Context, server mcpserver.Server, submission operation.WorkflowSubmission) (*mcpapp.DirectorySettlement, error) {
	return c.change(ctx, server, nil, submission)
}

func (c *ExternalConnector) change(ctx context.Context, server mcpserver.Server, replacement *mcpserver.Server, submission operation.WorkflowSubmission) (settle *mcpapp.DirectorySettlement, err error) {
	u, err := c.acquire(ctx)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, plugin.ErrUnavailable
	}
	defer func() {
		if settle == nil {
			err = errors.Join(err, u.lease.Close())
		}
	}()
	source, err := mcpserver.ConnectorSource(u.source.InstallationID(), u.source.Digest)
	if err != nil || server.DirectoryRevision != "" && source != server.Source {
		return nil, errors.Join(plugin.ErrStale, err)
	}
	if replacement != nil && (server.DirectoryRevision == "" || replacement.Enabled) {
		candidate := *replacement
		candidate.Source = source
		if err := candidate.CheckSecrets(); err != nil {
			return nil, err
		}
	}
	command := operation.Start(ctx, extension.Automatic, c.methods.Change.Method().Name(), "")
	invocation, err := operation.Capture(command, framecall.Target{Scope: extension.ScopeInstallation, Reference: u.source.InstallationID().String()})
	if err != nil {
		return nil, err
	}
	input := wire.Change{Name: server.Name.String(), Expected: server.DirectoryRevision}
	if replacement != nil {
		input.Replacement = &wire.Settings{
			Description: replacement.Description, Enabled: replacement.Enabled,
			HandshakeSeconds: wire.HandshakeSeconds(replacement.HandshakeMS / 1000),
		}
	}
	pending, err := c.vault.PrepareDirectoryChange(ctx, mcpapp.PendingDirectoryChange{
		Intent: mcpapp.DirectoryIntent{Source: u.source.ContributionSource(), Invocation: invocation, Change: input}, Receipt: submission.Receipt,
	}, replacement)
	if err != nil {
		return nil, err
	}
	return c.settleDirectory(submission.Dispatch(), u, pending, false)
}

func (c *ExternalConnector) RecoverDirectoryChange(ctx context.Context, receipt operation.ReplayClaim) (*mcpapp.DirectorySettlement, error) {
	pending, found, err := c.vault.PendingDirectoryChange(ctx, receipt)
	if err != nil || !found {
		return nil, err
	}
	return c.resumeDirectoryChange(ctx, pending)
}

func (c *ExternalConnector) restoreDirectoryChanges(ctx context.Context) error {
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

func (c *ExternalConnector) resumeDirectoryChange(ctx context.Context, pending mcpapp.PendingDirectoryChange) (settle *mcpapp.DirectorySettlement, err error) {
	u, err := c.acquireCaptured(ctx, pending.Intent.Source)
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	defer func() {
		if settle == nil {
			err = errors.Join(err, u.lease.Close())
		}
	}()
	return c.settleDirectory(ctx, u, pending, true)
}

func (c *ExternalConnector) settleDirectory(ctx context.Context, u *connectorUse, pending mcpapp.PendingDirectoryChange, recoverReceipt bool) (*mcpapp.DirectorySettlement, error) {
	intent := pending.Intent
	ctx, method, err := bindConnectorCommand(ctx, u, intent.Source, intent.Invocation, c.methods.Change)
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	var decision wire.Decision
	var found bool
	if recoverReceipt {
		decision, found, err = method.Receipt(ctx, intent.Change)
	}
	if err == nil && !found {
		// The Connector commits the directory and its receipt in one transaction.
		// The exact retained command can reach that same owner again after a lost request.
		decision, err = method.Call(ctx, intent.Change)
	}
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	var refusal error
	removed, deleted := decision.Removal()
	switch {
	case intent.Change.Replacement == nil && deleted:
	case intent.Change.Replacement != nil && decision.Revision() != "":
	case decision == wire.Busy:
		refusal = mcpapp.ErrServerBusy
	case decision == wire.Conflict:
		refusal = mcpapp.ErrDirectoryRevisionConflict
		if intent.Change.Expected == "" {
			refusal = mcpapp.ErrServerAlreadyExists
		}
	default:
		return nil, errors.Join(operation.ErrOutcomePending, mcpapp.ErrInvalidServerConfiguration)
	}
	name, err := mcpserver.ParseServerName(intent.Change.Name)
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	source, err := mcpserver.ConnectorSource(u.source.InstallationID(), u.source.Digest)
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	server := source.ID(name)
	result := mcpapp.DirectoryResult{ID: server, RemovedAt: removed}
	if refusal == nil && intent.Change.Replacement != nil {
		granted, err := c.materialize(ctx, u, wire.Entry{Name: name.String(), Revision: decision.Revision(), Settings: *intent.Change.Replacement})
		if err != nil {
			return nil, errors.Join(operation.ErrOutcomePending, err)
		}
		result.Saved = new(mcpapp.AcceptedServer(granted))
	}
	return &mcpapp.DirectorySettlement{
		Source: source, Name: name, Refusal: refusal,
		Complete: func(ctx context.Context) error {
			defer func() {
				if err := u.lease.Close(); err != nil {
					slog.ErrorContext(ctx, "mcp: release directory connector", telemetry.MCPServer(server.String()), telemetry.Error(err))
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

// connectorCommand is one retained connector command under its original invocation.
type connectorCommand[P, R any] struct {
	use    *connectorUse
	method frame.TypedMethod[P, R]
}

func bindConnectorCommand[P, R any](ctx context.Context, u *connectorUse, source extension.ContributionSource, invocation framecall.Invocation, method frame.TypedMethod[P, R]) (context.Context, connectorCommand[P, R], error) {
	if source != u.source.ContributionSource() {
		return ctx, connectorCommand[P, R]{}, plugin.ErrStale
	}
	ctx, err := framecall.WithInvocation(ctx, invocation)
	return ctx, connectorCommand[P, R]{use: u, method: method}, err
}

func (c connectorCommand[P, R]) Call(ctx context.Context, input P) (R, error) {
	return backend.Invoke(ctx, c.use.lease, c.use.source.ContributionID, c.method, input)
}

func (c connectorCommand[P, R]) Receipt(ctx context.Context, input P) (R, bool, error) {
	return backend.ReadReceipt(ctx, c.use.lease, c.method, input)
}

func (c *ExternalConnector) verifyGrant(ctx context.Context, u *connectorUse, intent mcpapp.DirectoryIntent, token, revision string) error {
	if intent.Change.Replacement == nil || intent.Change.Replacement.LaunchGrant != token {
		return mcpapp.ErrInvalidServerConfiguration
	}
	ctx, method, err := bindConnectorCommand(ctx, u, intent.Source, intent.Invocation, c.methods.Change)
	if err != nil {
		return err
	}
	decision, found, err := method.Receipt(ctx, intent.Change)
	if err != nil {
		return err
	}
	if !found {
		return plugin.ErrUnavailable
	}
	if decision.Revision() != revision {
		return mcpapp.ErrInvalidServerConfiguration
	}
	return nil
}

package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/extension"
	wire "github.com/Tangerg/flame/sdk/go/mcpconnector"
)

func (c *ExternalConnector) RecoverAuthorizationStart(ctx context.Context, receipt operation.ReplayClaim) (*mcpapp.AuthorizationStartSettlement, error) {
	pending, found, err := c.vault.PendingAuthorizationStart(ctx, receipt)
	if err != nil || !found {
		return nil, err
	}
	return c.resumeAuthorizationStart(ctx, pending)
}

func (c *ExternalConnector) restoreAuthorizationStarts(ctx context.Context) error {
	starts, err := c.vault.PendingAuthorizationStarts(ctx)
	if err != nil {
		return err
	}
	epoch := *c.epoch.Load()
	var result error
	for _, pending := range starts {
		if pending.Intent.Start.Epoch == epoch {
			continue
		}
		settlement, err := c.resumeAuthorizationStart(ctx, pending)
		if err == nil {
			err = settlement.Complete(ctx)
		}
		if err != nil {
			result = errors.Join(result, fmt.Errorf("mcp: restore authorization attempt %q: %w", pending.Intent.Start.AttemptID, err))
		}
	}
	return result
}

func (c *ExternalConnector) resumeAuthorizationStart(ctx context.Context, pending mcpapp.PendingAuthorizationStart) (settlement *mcpapp.AuthorizationStartSettlement, returned error) {
	u, err := c.acquireOriginal(ctx, pending.Intent.Connector)
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	defer func() {
		if settlement == nil {
			returned = errors.Join(returned, u.lease.Close())
		}
	}()
	return c.settleAuthorizationStart(ctx, u, pending, true)
}

func (c *ExternalConnector) settleAuthorizationStart(ctx context.Context, u *connectorUse, pending mcpapp.PendingAuthorizationStart, replay bool) (*mcpapp.AuthorizationStartSettlement, error) {
	intent := pending.Intent
	operationMethod := c.methods.Start
	if intent.Start.Epoch != u.epoch {
		operationMethod = c.methods.RetireStart
	}
	ctx, method, err := bindConnectorCommand(ctx, u, intent.Connector, intent.Invocation, operationMethod)
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	decision, err := method.Call(ctx, intent.Start)
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	settlement, err := c.authorizationStartSettlement(ctx, u, intent, decision, replay)
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	settlement.Complete = func(ctx context.Context) error {
		defer func() {
			if err := u.lease.Close(); err != nil {
				slog.ErrorContext(ctx, "mcp: release authorization connector", telemetry.MCPServer(settlement.Attempt.Server.String()), telemetry.Error(err))
			}
		}()
		payload, err := c.receipts.Authorization(settlement.Attempt, settlement.Refusal)
		if err != nil {
			return errors.Join(operation.ErrOutcomePending, err)
		}
		if err := c.vault.CompleteAuthorizationStart(ctx, pending, settlement.Refusal == nil, payload); err != nil {
			return errors.Join(operation.ErrOutcomePending, err)
		}
		return nil
	}
	return settlement, nil
}

func (c *ExternalConnector) authorizationStartSettlement(ctx context.Context, u *connectorUse, intent mcpapp.AuthorizationIntent, decision wire.StartDecision, replay bool) (*mcpapp.AuthorizationStartSettlement, error) {
	name, err := mcpserver.ParseServerName(intent.Start.Name)
	if err != nil {
		return nil, err
	}
	server, err := mcpserver.NewID(mcpserver.UserOrigin(), name)
	if err != nil {
		return nil, err
	}
	created, started := decision.StartTime()
	settlement := &mcpapp.AuthorizationStartSettlement{Attempt: mcpapp.AuthorizationAttempt{Server: server, CreatedAt: created, Status: mcpapp.AuthorizationAttemptPending}}
	switch {
	case decision == wire.StartUnavailable:
		settlement.Refusal = mcpapp.ErrUnknownServer
	case decision == wire.StartRetired:
		settlement.Refusal = mcpapp.ErrAuthorizationStartRetired
	case decision.Active() != "":
		id, err := mcpapp.ParseAuthorizationAttemptID(decision.Active())
		if err != nil {
			return nil, err
		}
		settlement.Refusal = mcpapp.AuthorizationConflict{ID: id}
	case started:
		settlement.Attempt.ID, err = mcpapp.ParseAuthorizationAttemptID(intent.Start.AttemptID)
		if err != nil {
			return nil, err
		}
	default:
		return nil, mcpapp.ErrInvalidServerConfiguration
	}
	if settlement.Refusal != nil || intent.Start.Epoch != u.epoch {
		return settlement, nil
	}
	id := settlement.Attempt.ID
	if replay {
		attempt, err := c.readAuthorization(ctx, u, id, name, intent.Start.Epoch)
		switch {
		case errors.Is(err, mcpapp.ErrAuthorizationAttemptNotFound):
			return settlement, nil
		case err != nil:
			return nil, fmt.Errorf("mcp: read authorization %s before launch: %w", id, err)
		case attempt.Status != mcpapp.AuthorizationAttemptPending:
			return settlement, nil
		}
	}
	start := operation.Adopt(ctx, intent.Invocation.ID, intent.Invocation.Origin, intent.Invocation.Parent)
	finishContext := operation.Start(start, extension.Automatic, c.methods.Finish.Method().Name(), id.String())
	invocation, err := operation.Capture(finishContext, intent.Invocation.Target)
	if err != nil {
		return nil, err
	}
	settlement.Transport = &mcpapp.AuthorizationTransport{
		Grant: mcpapp.AuthorizationGrant{ID: id, Recipient: intent.Recipient, Owner: intent.Owner, ExpiresAt: settlement.Attempt.ExpiresAt()},
		Report: func(ctx context.Context, status mcpapp.AuthorizationAttemptStatus) error {
			return c.recordAuthorizationFinish(ctx, mcpapp.AuthorizationFinish{ID: id, Invocation: invocation, Outcome: wire.Outcome(status)})
		},
	}
	return settlement, nil
}

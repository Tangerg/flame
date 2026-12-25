package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	wire "github.com/Tangerg/flame/sdk/go/mcpconnector"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	frame "github.com/Tangerg/frame/sdk/go"
)

const maxAuthorizationDeliveryRetry = 30 * time.Second

func (c *ExternalConnector) recordAuthorizationFinish(ctx context.Context, finish mcpapp.AuthorizationFinish) error {
	if err := c.vault.RecordAuthorizationFinish(ctx, finish); err != nil {
		return err
	}
	c.SourcesChanged()
	return nil
}

// SourcesChanged reports that the installation owning a pending
// authorization outcome may have become available.
func (c *ExternalConnector) SourcesChanged() {
	select {
	case c.authorizationWork <- struct{}{}:
	default:
	}
}

// A failed delivery retries with backoff because nothing announces that an
// unavailable connector's cause cleared.
func (c *ExternalConnector) RunAuthorizationDelivery(ctx context.Context) {
	failures := 0
	for ctx.Err() == nil {
		var retry <-chan time.Time
		if err := c.deliverAuthorizationFinishes(ctx); err != nil && ctx.Err() == nil {
			if failures == 0 {
				slog.WarnContext(ctx, "mcp: authorization outcomes await their connector receipts", telemetry.Error(err))
			}
			retry = time.After(min(time.Second<<min(failures, 5), maxAuthorizationDeliveryRetry))
			failures++
		} else {
			failures = 0
		}
		select {
		case <-ctx.Done():
		case <-c.authorizationWork:
		case <-retry:
		}
	}
}

func (c *ExternalConnector) deliverAuthorizationFinishes(ctx context.Context) error {
	c.authorizationMu.Lock()
	defer c.authorizationMu.Unlock()
	return c.deliverAuthorizationFinishesLocked(ctx, nil)
}

func (c *ExternalConnector) deliverAuthorizationFinishesLocked(ctx context.Context, scope *connectorUse) error {
	finishes, err := c.vault.PendingAuthorizationFinishes(ctx)
	if err != nil {
		return err
	}
	var result error
	for _, pending := range finishes {
		u := scope
		if scope != nil && pending.Route.Connector != scope.source.Choice() {
			continue
		}
		if u == nil {
			u, err = c.acquireOriginal(ctx, pending.Route.Connector)
			if err != nil {
				result = errors.Join(result, fmt.Errorf("mcp: borrow the owner of %s: %w", pending.ID, err))
				continue
			}
		}
		err := c.settleAuthorizationFinish(ctx, u, pending)
		if scope == nil {
			err = errors.Join(err, u.lease.Close())
		}
		if err != nil {
			result = errors.Join(result, fmt.Errorf("mcp: settle %s: %w", pending.ID, err))
		}
	}
	return result
}

func (c *ExternalConnector) settleAuthorizationFinish(ctx context.Context, u *connectorUse, pending mcpapp.PendingAuthorizationFinish) error {
	command, err := bindConnectorCommand(u, pending.Route.Connector, pending.Invocation, c.methods.Finish)
	if err != nil {
		return err
	}
	decision, err := command.Call(ctx, wire.Completion{ID: pending.ID.String(), Epoch: pending.Route.Epoch, Status: pending.Outcome})
	if !finishDecided(err) {
		return err
	}
	if err != nil || decision != wire.Applied && decision != wire.Conflict {
		slog.ErrorContext(ctx, "mcp: the connector refused an authorization outcome", slog.String("mcp.authorization_attempt", pending.ID.String()), telemetry.Error(err))
	}
	if err := c.vault.CompleteAuthorizationFinish(ctx, pending.ID); err != nil {
		return err
	}
	// Only the captured connector's answer makes the outcome visible to readers.
	c.publish.Notify(invalidation.ForMCP(mcpserver.UserSource().ID(pending.Route.Name)))
	return nil
}

// finishDecided reports whether the connector took a decision on an outcome. It
// still waits for one that failed there without a decision.
func finishDecided(err error) bool {
	refusal, refused := frame.RefusalOf(err)
	return err == nil || backend.Stated(err) && !(refused && refusal.Code == pluginsdk.FailedCode)
}

func (c *ExternalConnector) restoreAuthorizationEpochs(ctx context.Context) error {
	connectors, err := c.vault.AuthorizationConnectors(ctx)
	if err != nil {
		return err
	}
	var result error
	for _, connector := range connectors {
		u, err := c.acquireOriginal(ctx, connector)
		if errors.Is(err, plugin.ErrUnavailable) {
			continue
		}
		if err != nil {
			result = errors.Join(result, err)
			continue
		}
		result = errors.Join(result, c.recoverAuthorizationEpoch(ctx, u), u.lease.Close())
	}
	return result
}

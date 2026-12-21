package mcp

import (
	"context"
	"errors"
	"time"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/instant"
	wire "github.com/Tangerg/flame/sdk/go/mcpconnector"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func (c *ExternalConnector) AdmitProbe(ctx context.Context) (mcpserver.Source, func() error, error) {
	u, err := c.acquire(ctx)
	if err != nil {
		return mcpserver.Source{}, nil, err
	}
	if u == nil {
		return mcpserver.Source{}, nil, plugin.ErrUnavailable
	}
	source, err := mcpserver.ConnectorSource(u.source.InstallationID(), u.source.Digest)
	if err != nil {
		return mcpserver.Source{}, nil, errors.Join(err, u.lease.Close())
	}
	return source, func() error { return u.lease.Close() }, nil
}

func (c *ExternalConnector) StartAuthorization(ctx context.Context, server mcpserver.Server, id mcpapp.AuthorizationAttemptID, submission operation.WorkflowSubmission) (settlement *mcpapp.AuthorizationStartSettlement, returned error) {
	u, err := c.acquire(ctx)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, plugin.ErrUnavailable
	}
	defer func() {
		if settlement == nil {
			returned = errors.Join(returned, u.lease.Close())
		}
	}()
	if err := c.recoverAuthorizationEpoch(ctx, u); err != nil {
		return nil, err
	}
	intent, err := c.prepareAuthorizationStart(ctx, u, server, id)
	if err != nil {
		return nil, err
	}
	pending := mcpapp.PendingAuthorizationStart{Intent: intent, Receipt: submission.Receipt}
	if err := c.vault.PrepareAuthorizationStart(ctx, pending); err != nil {
		return nil, err
	}
	return c.settleAuthorizationStart(submission.Dispatch(), u, pending, false)
}

func (c *ExternalConnector) prepareAuthorizationStart(ctx context.Context, u *connectorUse, server mcpserver.Server, id mcpapp.AuthorizationAttemptID) (mcpapp.AuthorizationIntent, error) {
	e, found, err := c.find(ctx, u, server.Name)
	if err != nil {
		return mcpapp.AuthorizationIntent{}, err
	}
	if !found {
		return mcpapp.AuthorizationIntent{}, mcpapp.ErrUnknownServer
	}
	current, err := c.materialize(ctx, u, e)
	if err != nil {
		return mcpapp.AuthorizationIntent{}, err
	}
	if current.Version() != server.Version() || !current.SameConnection(server) {
		return mcpapp.AuthorizationIntent{}, plugin.ErrStale
	}
	target, eligible := current.OAuthTarget()
	if !eligible {
		return mcpapp.AuthorizationIntent{}, mcpapp.ErrAuthorizationUnsupported
	}
	command := operation.Bind(ctx, c.methods.Start.Method().Name(), operation.Identity(ctx))
	invocation, err := operation.Capture(command, framecall.Target{Scope: extension.ScopeInstallation, Reference: u.source.InstallationID().String()})
	if err != nil {
		return mcpapp.AuthorizationIntent{}, err
	}
	return mcpapp.AuthorizationIntent{
		Source: u.source.ContributionSource(), Invocation: invocation,
		Start:     wire.Start{Name: e.Name, Grant: e.LaunchGrant, Epoch: u.epoch, AttemptID: id.String()},
		Recipient: target.Fingerprint(), Owner: operation.ScopedKey(ctx, "mcp-authorization"),
	}, nil
}

func (c *ExternalConnector) ReadAuthorization(ctx context.Context, id mcpapp.AuthorizationAttemptID) (_ mcpapp.AuthorizationAttempt, err error) {
	route, found, err := c.vault.AuthorizationRoute(ctx, id)
	if err != nil {
		return mcpapp.AuthorizationAttempt{}, err
	}
	if !found {
		return mcpapp.AuthorizationAttempt{}, mcpapp.ErrAuthorizationAttemptNotFound
	}
	u, err := c.acquireCaptured(ctx, route.Source)
	if errors.Is(err, plugin.ErrUnavailable) {
		return mcpapp.AuthorizationAttempt{}, errors.Join(mcpapp.ErrAuthorizationOwnerUnavailable, err)
	}
	if err != nil {
		return mcpapp.AuthorizationAttempt{}, err
	}
	defer func() { err = errors.Join(err, u.lease.Close()) }()
	return c.readAuthorization(ctx, u, id, route.Name, route.Epoch)
}

func (c *ExternalConnector) readAuthorization(ctx context.Context, u *connectorUse, id mcpapp.AuthorizationAttemptID, name mcpserver.ServerName, epoch string) (mcpapp.AuthorizationAttempt, error) {
	result, err := connectorCall(ctx, u, c.methods.Get, wire.Request{ID: id.String(), Epoch: epoch})
	if err != nil {
		return mcpapp.AuthorizationAttempt{}, err
	}
	a := result.Attempt
	if a == nil {
		return mcpapp.AuthorizationAttempt{}, mcpapp.ErrAuthorizationAttemptNotFound
	}
	status := mcpapp.AuthorizationAttemptStatus(a.Status)
	if a.ID != id.String() || a.Name != name.String() || !status.Valid() {
		return mcpapp.AuthorizationAttempt{}, mcpapp.ErrInvalidServerConfiguration
	}
	server, err := mcpserver.NewID(mcpserver.UserOrigin(), name)
	if err != nil {
		return mcpapp.AuthorizationAttempt{}, err
	}
	created, err := time.Parse(time.RFC3339Nano, a.StartedAt)
	if err != nil {
		return mcpapp.AuthorizationAttempt{}, err
	}
	if created.IsZero() {
		return mcpapp.AuthorizationAttempt{}, mcpapp.ErrInvalidServerConfiguration
	}
	if err := instant.Validate(created); err != nil {
		return mcpapp.AuthorizationAttempt{}, err
	}
	value := mcpapp.AuthorizationAttempt{ID: id, Server: server, Status: status, CreatedAt: created.UTC()}
	if a.FinishedAt != "" {
		finished, err := time.Parse(time.RFC3339Nano, a.FinishedAt)
		if err != nil {
			return mcpapp.AuthorizationAttempt{}, err
		}
		if err := instant.Validate(finished); err != nil {
			return mcpapp.AuthorizationAttempt{}, err
		}
		if finished.Before(created) {
			return mcpapp.AuthorizationAttempt{}, mcpapp.ErrInvalidServerConfiguration
		}
		finished = finished.UTC()
		value.FinishedAt = &finished
	}
	if (status == mcpapp.AuthorizationAttemptPending) != (value.FinishedAt == nil) {
		return mcpapp.AuthorizationAttempt{}, mcpapp.ErrInvalidServerConfiguration
	}
	return value, nil
}

func (c *ExternalConnector) CurrentAuthorizations(ctx context.Context) (map[mcpserver.ServerName]mcpapp.AuthorizationAttemptID, error) {
	current := make(map[mcpserver.ServerName]mcpapp.AuthorizationAttemptID)
	_, err := c.use(ctx, func(u *connectorUse) error {
		latest, err := c.vault.LatestAuthorizations(ctx, u.source.ContributionSource(), u.epoch)
		if err != nil {
			return err
		}
		for name, id := range latest {
			attempt, err := c.readAuthorization(ctx, u, id, name, u.epoch)
			if errors.Is(err, mcpapp.ErrAuthorizationAttemptNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if attempt.Status == mcpapp.AuthorizationAttemptPending {
				current[name] = id
			}
		}
		return nil
	})
	return current, err
}

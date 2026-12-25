package mcp

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type AuthorizationAttemptStatus string

const (
	AuthorizationAttemptUnconfirmed AuthorizationAttemptStatus = AuthorizationAttemptStatus(mcpconnector.Unconfirmed)
	AuthorizationAttemptPending     AuthorizationAttemptStatus = AuthorizationAttemptStatus(mcpconnector.Pending)
	AuthorizationAttemptSucceeded   AuthorizationAttemptStatus = AuthorizationAttemptStatus(mcpconnector.Succeeded)
	AuthorizationAttemptFailed      AuthorizationAttemptStatus = AuthorizationAttemptStatus(mcpconnector.Failed)
	AuthorizationAttemptCanceled    AuthorizationAttemptStatus = AuthorizationAttemptStatus(mcpconnector.Canceled)
	AuthorizationAttemptDenied      AuthorizationAttemptStatus = AuthorizationAttemptStatus(mcpconnector.Denied)
	AuthorizationAttemptExpired     AuthorizationAttemptStatus = AuthorizationAttemptStatus(mcpconnector.Expired)
)

func (a AuthorizationAttemptStatus) Valid() bool {
	return a == AuthorizationAttemptDenied || a == AuthorizationAttemptExpired || a == AuthorizationAttemptPending || a == AuthorizationAttemptSucceeded ||
		a == AuthorizationAttemptFailed || a == AuthorizationAttemptCanceled || a == AuthorizationAttemptUnconfirmed
}

type AuthorizationConflict struct{ ID AuthorizationAttemptID }

func (AuthorizationConflict) Error() string { return "mcp: authorization is in progress" }

var (
	ErrAuthorizationDenied  = errors.New("mcp: authorization denied")
	ErrAuthorizationExpired = errors.New("mcp: authorization expired")
)

type AuthorizationGrant struct {
	ID        AuthorizationAttemptID
	Recipient framevalue.Digest
	Owner     string
	ExpiresAt time.Time
}

func (a AuthorizationAttempt) ExpiresAt() time.Time {
	return a.CreatedAt.Add(mcpconnector.AuthorizationLifetime)
}

type AuthorizationAttempt struct {
	URL        string
	ID         AuthorizationAttemptID
	Server     mcpserver.ID
	Status     AuthorizationAttemptStatus
	CreatedAt  time.Time
	FinishedAt *time.Time
}

func (c *Coordinator) StartAuthorization(ctx context.Context, server DirectoryTarget, submission operation.WorkflowSubmission) error {
	write, err := c.beginMutation(ctx)
	if err != nil {
		return err
	}
	defer write.close()
	target, err := c.authorizationTarget(write.requestCtx, server)
	if err != nil {
		return err
	}
	settlement, err := c.external.StartAuthorization(write.requestCtx, target, newAuthorizationAttemptID(), submission)
	if err != nil {
		return err
	}
	return c.completeAuthorizationStart(write, settlement)
}

func (c *Coordinator) RecoverAuthorization(ctx context.Context, receipt operation.ReplayClaim) error {
	write, err := c.beginMutation(ctx)
	if err != nil {
		return err
	}
	defer write.close()
	settlement, err := c.external.RecoverAuthorizationStart(write.requestCtx, receipt)
	if err != nil {
		return err
	}
	if settlement == nil {
		return operation.ErrInProgress
	}
	return c.completeAuthorizationStart(write, settlement)
}

func (c *Coordinator) completeAuthorizationStart(write *mutationScope, settlement *AuthorizationStartSettlement) error {
	// The receipt must outlive the interactive transport, which cannot be resumed after a crash.
	if err := settlement.Complete(write.ownerCtx); err != nil {
		return err
	}
	if settlement.Transport != nil {
		c.launchAuthorization(write, settlement)
	}
	return settlement.Refusal
}

func (c *Coordinator) authorizationTarget(ctx context.Context, server DirectoryTarget) (mcpserver.Server, error) {
	target, err := c.connectionTarget(ctx, server)
	if err != nil {
		return mcpserver.Server{}, err
	}
	if _, eligible := target.OAuthTarget(); server.Server.Origin().Kind() != mcpserver.OriginUser || !eligible {
		return mcpserver.Server{}, ErrAuthorizationUnsupported
	}
	return target, nil
}

func (c *Coordinator) launchAuthorization(write *mutationScope, settlement *AuthorizationStartSettlement) {
	server, attempt, transport := settlement.Attempt.Server, settlement.Attempt.ID, settlement.Transport
	finish := func(status AuthorizationAttemptStatus) {
		if err := transport.Report(context.WithoutCancel(write.ownerCtx), status); err != nil {
			slog.ErrorContext(write.ownerCtx, "mcp: record authorization outcome", slog.String("attempt", attempt.String()), telemetry.Error(err))
		}
	}
	begin := func(ctx context.Context) (Attempt, error) {
		return c.connections.BeginAuthorize(ctx, server, transport.Grant)
	}
	start := make(chan struct{})
	defer close(start)
	err := c.dispatchConnection(write.ownerCtx, server, begin, start, func(err error) {
		finish(authorizationEnd(err))
	})
	if err != nil {
		slog.ErrorContext(write.ownerCtx, "mcp: start accepted authorization", telemetry.MCPServer(server.String()), telemetry.Error(err))
		finish(AuthorizationAttemptFailed)
		return
	}
	write.unlock()
	c.invalidations.Notify(invalidation.ForMCP(server))
}

func (c *Coordinator) AuthorizationAttempt(ctx context.Context, id string) (AuthorizationAttempt, error) {
	parsed, err := ParseAuthorizationAttemptID(id)
	if err != nil {
		return AuthorizationAttempt{}, ErrAuthorizationAttemptNotFound
	}
	attempt, err := c.external.ReadAuthorization(ctx, parsed)
	if err == nil && attempt.Status == AuthorizationAttemptPending {
		attempt.URL = c.connections.AuthorizationURL(ctx, attempt.Server, attempt.ID)
	}
	return attempt, err
}

func authorizationEnd(err error) AuthorizationAttemptStatus {
	switch {
	case err == nil:
		return AuthorizationAttemptSucceeded
	case errors.Is(err, ErrAuthorizationDenied):
		return AuthorizationAttemptDenied
	case errors.Is(err, ErrAuthorizationExpired):
		return AuthorizationAttemptExpired
	case errors.Is(err, context.Canceled), errors.Is(err, mcpserver.ErrOAuthSessionSuperseded):
		return AuthorizationAttemptCanceled
	default:
		return AuthorizationAttemptFailed
	}
}

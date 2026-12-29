package mcp

import (
	"context"
	"errors"
	"fmt"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/go-sdk/auth"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func (c *connections) configure(attempt *attempt, prepared *launch) error {
	cfg := prepared.server
	c.mu.Lock()
	if err := c.cancellationErr(attempt.ctx); !c.currentAttemptLocked(attempt) || err != nil {
		c.mu.Unlock()
		return errors.Join(errConnectionSuperseded, err)
	}
	target := attempt.target
	oauth := reusableOAuth(target.config, cfg, target.oauth)
	target.oauth = oauth
	target.config = cfg.Clone()
	c.mu.Unlock()

	if grant, ok := cfg.OAuthTarget(); ok && oauth == nil {
		var err error
		oauth, err = restoreOAuthHandler(attempt.ctx, c.lifetime, c.oauthSessions, grant)
		if err != nil {
			return err
		}
		c.mu.Lock()
		if err := c.cancellationErr(attempt.ctx); !c.currentAttemptLocked(attempt) || err != nil {
			c.mu.Unlock()
			return errors.Join(errConnectionSuperseded, err)
		}
		target.oauth = oauth
		c.mu.Unlock()
	}
	prepared.oauth = oauth
	return c.dialAndSwap(attempt.ctx, attempt, prepared, nil)
}

func reusableOAuth(current, candidate mcpserver.Server, handler auth.OAuthHandler) auth.OAuthHandler {
	currentTarget, currentOK := current.OAuthTarget()
	candidateTarget, candidateOK := candidate.OAuthTarget()
	if handler == nil || !currentOK || !candidateOK || currentTarget.Fingerprint() != candidateTarget.Fingerprint() {
		return nil
	}
	return handler
}

func (c *connections) authorize(attempt *attempt, prepared *launch) (err error) {
	cfg := prepared.server
	target, _ := cfg.OAuthTarget()
	c.mu.Lock()
	if err := c.cancellationErr(attempt.ctx); !c.currentAttemptLocked(attempt) || err != nil {
		c.mu.Unlock()
		return errors.Join(errConnectionSuperseded, err)
	}
	if attempt.target.session == nil {
		attempt.target.config = cfg.Clone()
		attempt.target.oauth = nil
	}
	c.mu.Unlock()

	ctx, cancel := context.WithDeadlineCause(attempt.ctx, attempt.plan.authorization.ExpiresAt, mcpapp.ErrAuthorizationExpired)
	flow, err := newOAuthFlow(ctx)
	if err != nil {
		cancel()
		c.failAttempt(attempt, err, mcpserver.FailureAuthorization)
		return err
	}
	defer func() {
		cancel()
		err = errors.Join(err, flow.close(ctx))
	}()
	flow.ready = func() { c.authorizationReady(cfg.Name) }
	c.mu.Lock()
	attempt.flow = flow
	c.mu.Unlock()
	handler, err := newOAuthHandler(ctx, c.lifetime, flow.redirectURI, flow.fetch, c.oauthSessions, target)
	if err != nil {
		c.failAttempt(attempt, err, mcpserver.FailureAuthorization)
		return err
	}
	return c.dialAndSwap(ctx, attempt, prepared, handler)
}

func (c *connections) adoptLaunchSession(ctx context.Context, prepared *launch) (*sdk.ClientSession, *ownedSession, uint64, error) {
	session, cleanupSession, err := dial(ctx, c.lifetime, c.client, prepared.server, c.environment, prepared.oauth)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ownSessionLocked(session, cleanupSession)
	owned := c.sessions[session]
	var catalogVersion uint64
	if owned != nil {
		catalogVersion = owned.catalogVersion
	}
	return session, owned, catalogVersion, err
}

func (c *connections) dialAndSwap(ctx context.Context, attempt *attempt, prepared *launch, signIn *authorizationAttemptHandler) error {
	cfg := prepared.server
	connecting, cancel := ctx, context.CancelFunc(func() {})
	if signIn != nil {
		// Here the server waits for a person.
		prepared.oauth = signIn
	} else {
		connecting, cancel = answering(ctx, cfg)
	}
	defer cancel()
	session, owned, catalogVersion, err := c.adoptLaunchSession(connecting, prepared)
	step := mcpserver.FailureConnection
	var verifiedTools []listedTool
	if err == nil {
		verifiedTools, err = sourceTools(connecting, c, cfg, session)
		step = mcpserver.FailureToolDiscovery
	}
	if signIn != nil {
		signIn.finish()
	}
	c.mu.Lock()
	if owned != nil && owned.ended != nil {
		err = errors.Join(err, owned.ended)
		step = mcpserver.FailureConnection
	}
	// Authorization may expire while waiting for the publication lock.
	err = errors.Join(err, c.cancellationErr(ctx))
	current := c.currentAttemptLocked(attempt) && c.cancellationErr(attempt.ctx) == nil
	closed := c.closed
	if closed || !current {
		// Shutdown ran while dialing outside the lock; storing the fresh session would
		// strand it past Shutdown's sweep.
		c.mu.Unlock()
		closeErr := c.closeSession(attempt.ctx, session)
		if closed {
			return errors.Join(errConnectionsClosed, c.cancellationErr(attempt.ctx), err, closeErr)
		}
		return errors.Join(errConnectionSuperseded, c.cancellationErr(attempt.ctx), err, closeErr)
	}
	if err == nil && signIn != nil {
		// The current attempt must own the recipient through credential publication.
		err = signIn.admit(ctx)
		step = mcpserver.FailureAuthorization
	}
	target := attempt.target
	target.attempt = nil
	switch {
	case err == nil:
		c.connectLocked(attempt, session, owned, prepared, verifiedTools, catalogVersion)
		c.publishToolsLocked(target.name)
	case target.session == nil:
		target.fail(err, step)
		c.publishToolsLocked(target.name)
	}
	// Teardown must run outside mu.
	staleSession := session
	if err == nil {
		staleSession = nil
	}
	c.mu.Unlock()

	if staleSession != nil {
		err = errors.Join(err, c.closeSession(attempt.ctx, staleSession))
	}
	return err
}

func (c *connections) connectLocked(attempt *attempt, session *sdk.ClientSession, owned *ownedSession, prepared *launch, tools []listedTool, catalogVersion uint64) {
	cfg := prepared.server
	target := attempt.target
	previous := target.session
	target.markConnected(session, tools, catalogVersion)
	if owned != nil && owned.toolChanges != nil {
		c.watchToolChangesLocked(session, owned, cfg)
	}
	target.config = cfg.Clone()
	target.oauth = prepared.oauth
	c.retireSessionLocked(previous)
}

var errConnectionSuperseded = errors.New("mcp: connection operation superseded")

func (c *connections) refuse(ctx context.Context, name mcpserver.Name, failure mcpserver.ConnectionFailure) error {
	if err := name.Validate(); err != nil {
		return fmt.Errorf("mcp: refused server: %w", err)
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return errConnectionsClosed
	}
	if err := c.cancellationErr(ctx); err != nil {
		c.mu.Unlock()
		return err
	}
	target := c.findLocked(name)
	if target == nil {
		target = &server{name: name}
		c.servers = append(c.servers, target)
	}
	if target.attempt != nil {
		target.attempt.cancel()
		target.attempt = nil
	}
	withdrawn := target.session
	target.fail(nil, failure)
	c.retireSessionLocked(withdrawn)
	c.publishToolsLocked(name)
	c.mu.Unlock()
	return nil
}

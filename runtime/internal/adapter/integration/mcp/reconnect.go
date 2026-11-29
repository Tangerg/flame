package mcp

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/frame"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

func (c *connections) configure(attempt *attempt, prepared *launch) error {
	cfg := &prepared.config
	c.mu.Lock()
	if err := c.cancellationErr(attempt.ctx); !c.currentAttempt(attempt) || err != nil {
		c.mu.Unlock()
		return errors.Join(errConnectionSuperseded, err)
	}
	target := attempt.target
	oauth := reusableOAuth(target.config, cfg.Server, target.oauth)
	if oauth == nil {
		oauth = cfg.oauth
	}
	target.oauth = oauth
	target.config = cfg.Server.Clone()
	cfg.oauth = oauth
	c.mu.Unlock()

	if grant, ok := cfg.OAuthTarget(); ok && oauth == nil {
		var err error
		oauth, err = restoreOAuthHandler(attempt.ctx, c.lifetime, c.oauthSessions, grant)
		if err != nil {
			return err
		}
		c.mu.Lock()
		if err := c.cancellationErr(attempt.ctx); !c.currentAttempt(attempt) || err != nil {
			c.mu.Unlock()
			return errors.Join(errConnectionSuperseded, err)
		}
		target.oauth = oauth
		c.mu.Unlock()
		cfg.oauth = oauth
	}
	return c.dialAndSwap(attempt.ctx, attempt, prepared, cfg.HandshakeTimeout, nil)
}

func reusableOAuth(current, candidate mcpserver.Server, handler oauthAuthorization) oauthAuthorization {
	currentTarget, currentOK := current.OAuthTarget()
	candidateTarget, candidateOK := candidate.OAuthTarget()
	if handler == nil || !currentOK || !candidateOK || currentTarget.Fingerprint() != candidateTarget.Fingerprint() {
		return nil
	}
	return handler
}

func (c *connections) authorize(attempt *attempt, prepared *launch) (err error) {
	cfg := &prepared.config
	if cfg.oauth != nil {
		return errors.New("mcp: explicit authorization cannot supply an OAuth handler")
	}
	target, _ := cfg.OAuthTarget()
	c.mu.Lock()
	if err := c.cancellationErr(attempt.ctx); !c.currentAttempt(attempt) || err != nil {
		c.mu.Unlock()
		return errors.Join(errConnectionSuperseded, err)
	}
	if attempt.target.session == nil {
		attempt.target.config = cfg.Server.Clone()
		attempt.target.oauth = nil
	}
	c.mu.Unlock()

	// The human flow has its own deadline; a handshake timeout cannot bound it.
	ctx, cancel := context.WithTimeout(attempt.ctx, oauthFlowTimeout)
	flow, err := newOAuthFlow(ctx)
	if err != nil {
		cancel()
		c.failAttempt(attempt, mcpserver.FailureAuthorization, err)
		return err
	}
	defer func() {
		cancel()
		err = errors.Join(err, flow.close(ctx))
	}()
	handler, err := newOAuthHandler(ctx, c.lifetime, flow.redirectURI, flow.fetch, c.oauthSessions, target)
	if err != nil {
		c.failAttempt(attempt, mcpserver.FailureAuthorization, err)
		return err
	}
	return c.dialAndSwap(ctx, attempt, prepared, mcpserver.HandshakeTimeout{}, handler)
}

func (c *connections) adoptLaunchSession(ctx context.Context, prepared *launch, handshake mcpserver.HandshakeTimeout) (*sdk.ClientSession, *ownedSession, uint64, error) {
	var session *sdk.ClientSession
	var cleanupSession sessionCleanup
	var observation *installedObservation
	var err error
	if prepared.managed != nil {
		observation = prepared.managed.observe()
		session, cleanupSession = observation.session, observation.retire
		prepared.retire = func() error { return prepared.managed.release(context.WithoutCancel(ctx)) }
	} else {
		session, cleanupSession, err = dial(ctx, c.lifetime, c.client, prepared, handshake)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if prepared.managed == nil {
		err = errors.Join(err, c.ownSessionLocked(session, cleanupSession))
	} else if session != nil && c.sessions[session] == nil {
		c.trackSessionLocked(session, &ownedSession{closeFn: cleanupSession, managed: observation})
	}
	owned := c.sessions[session]
	var toolVersion uint64
	if owned != nil {
		toolVersion = owned.toolVersion
	}
	return session, owned, toolVersion, err
}

func (c *connections) dialAndSwap(ctx context.Context, attempt *attempt, prepared *launch, handshake mcpserver.HandshakeTimeout, signIn *authorizationAttemptHandler) error {
	if signIn != nil {
		prepared.config.oauth = signIn
	}
	cfg := prepared.config
	session, owned, toolVersion, err := c.adoptLaunchSession(ctx, prepared, handshake)
	step := mcpserver.FailureConnection
	var verifiedTools []Executable
	if err == nil {
		verifiedTools, step, err = c.proveSession(ctx, cfg, session, prepared.admission.Run, handshake)
	}
	if signIn != nil {
		signIn.finish()
	}
	if prepared.managed != nil {
		err = errors.Join(err, prepared.close())
	}
	c.mu.Lock()
	if owned != nil && owned.end != nil {
		select {
		case <-owned.end.done:
			err = errors.Join(err, errSessionEnded, owned.end.err)
			step = mcpserver.FailureConnection
		default:
		}
	}
	// Authorization may expire while waiting for the publication lock.
	err = errors.Join(err, c.cancellationErr(ctx))
	current := c.currentAttempt(attempt) && c.cancellationErr(attempt.ctx) == nil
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
		c.connectLocked(attempt, session, owned, cfg, verifiedTools, toolVersion)
		c.publishToolsLocked(target.id)
	case target.session == nil:
		target.fail(err, step)
		c.publishToolsLocked(target.id)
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

func (c *connections) connectLocked(attempt *attempt, session *sdk.ClientSession, owned *ownedSession, cfg ServerConfig, tools []Executable, toolVersion uint64) {
	target := attempt.target
	previous := target.session
	for index := range tools {
		tools[index].catalogVersion = toolVersion
	}
	target.markConnected(session, tools)
	if owned != nil && owned.toolChanges != nil {
		c.watchToolChangesLocked(session, owned, cfg, toolVersion)
	}
	target.config = cfg.Server.Clone()
	target.oauth = cfg.oauth
	c.retireSessionLocked(previous)
}

func (c *connections) proveSession(ctx context.Context, cfg ServerConfig, session *sdk.ClientSession, admit func(context.Context, *sdk.ClientSession) error, handshake mcpserver.HandshakeTimeout) ([]Executable, mcpserver.ConnectionFailure, error) {
	if admit != nil {
		admissionCtx := ctx
		if duration, bounded := handshake.Duration(); bounded {
			var cancel context.CancelFunc
			admissionCtx, cancel = context.WithTimeout(ctx, duration)
			defer cancel()
		}
		if err := admitSession(admissionCtx, session, admit); err != nil {
			return nil, mcpserver.FailureConfiguration, err
		}
	}
	tools, err := sourceTools(ctx, c, cfg, session)
	return tools, mcpserver.FailureToolDiscovery, err
}

func admitSession(ctx context.Context, session *sdk.ClientSession, admit func(context.Context, *sdk.ClientSession) error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("mcp: connection admission panicked: %v\n%s", recovered, debug.Stack())
		}
	}()
	return errors.Join(admit(ctx, session), frame.ContextError(ctx))
}

var errConnectionSuperseded = errors.New("mcp: connection operation superseded")

func (c *connections) refuse(ctx context.Context, name mcpserver.ID, failure mcpserver.ConnectionFailure) error {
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
	target := c.find(name)
	if target == nil {
		target = &server{id: name}
		c.servers = append(c.servers, target)
	}
	if target.attempt != nil {
		target.attempt.cancel()
		target.attempt = nil
	}
	withdrawn := target.session
	target.markFailed(failure, nil)
	c.retireSessionLocked(withdrawn)
	c.publishToolsLocked(name)
	c.mu.Unlock()
	return nil
}

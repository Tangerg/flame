package mcp

import (
	"context"
	"errors"
	"os/exec"
	"sync"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/frame"
	sdk "github.com/Tangerg/go-sdk/mcp"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

var errConnectionsClosed = errors.New("mcp: connections closed")

type server struct {
	id                     mcpserver.ID
	config                 mcpserver.Server
	session                *sdk.ClientSession
	tools                  []Executable
	verifiedCatalogVersion uint64
	unavailable            mcpserver.ConnectionState
	failure                mcpserver.ConnectionFailure
	cause                  error

	oauth oauthAuthorization

	attempt *attempt
}

func (s *server) name() mcpserver.ID { return s.id }

func (s *server) matchesConnection(target mcpserver.Server) bool {
	if s.attempt != nil {
		return s.attempt.plan.accepts(target)
	}
	return s.config.SameConnection(target)
}

func (s *server) connectionState() mcpserver.ConnectionState {
	switch {
	case s.session != nil:
		return mcpserver.ConnectionConnected
	case s.attempt != nil:
		return mcpserver.ConnectionConnecting
	default:
		return s.unavailable
	}
}

func (s *server) clearConnection() {
	s.session, s.tools, s.unavailable, s.failure, s.cause = nil, nil, "", "", nil
}

func (s *server) markConnected(session *sdk.ClientSession, tools []Executable, version uint64) {
	for index := range tools {
		tools[index].catalogVersion = version
	}
	s.verifiedCatalogVersion = version
	s.session, s.tools, s.unavailable, s.failure, s.cause = session, tools, "", "", nil
}

func (s *server) markFailed(failure mcpserver.ConnectionFailure, cause error) {
	s.session, s.tools, s.unavailable, s.failure, s.cause = nil, nil, mcpserver.ConnectionFailed, failure, cause
}

func (s *server) fail(cause error, step mcpserver.ConnectionFailure) {
	switch {
	case errors.Is(cause, mcpserver.ErrAuthorizationRequired):
		s.session, s.tools, s.unavailable, s.failure, s.cause = nil, nil, mcpserver.ConnectionNeedsAuth, "", nil
		s.oauth = nil
	case errors.Is(cause, errStaticAuthorizationRejected):
		s.markFailed(mcpserver.FailureConfiguration, cause)
	default:
		s.markFailed(step, cause)
	}
}

type shutdownAttempt struct {
	done chan struct{}
	err  error
}

type sessionCloseAttempt struct {
	done chan struct{}
	err  error
}

type ownedSession struct {
	closeFn        func() error
	managed        *installedObservation
	close          *sessionCloseAttempt
	end            *sessionEnd
	toolChanges    chan struct{}
	catalogVersion uint64
	cancelTools    context.CancelFunc
}

type sessionEnd struct {
	done chan struct{}
	err  error
}

type connections struct {
	lifetime  context.Context
	callbacks *pluginmcp.Callbacks
	mu        sync.Mutex
	servers   []*server
	client    *sdk.Client
	// onTools runs while mu is held, so it must be an in-memory publication that never
	// blocks or calls back into connections.
	onTools       func([]Executable, []mcpserver.ID)
	closed        bool
	shutdownState *shutdownAttempt
	sessions      map[*sdk.ClientSession]*ownedSession
	retirements   map[*sessionCloseAttempt]struct{}

	oauthSessions oauthSessionStore

	attempts  sync.WaitGroup
	observers sync.WaitGroup
}

func (c *connections) cancellationErr(ctx context.Context) error {
	return errors.Join(frame.ContextError(ctx), frame.ContextError(c.lifetime))
}

func (c *connections) setToolSink(sink func([]Executable, []mcpserver.ID)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onTools = sink
	c.publishToolsLocked()
}

func clientImplementation() *sdk.Implementation {
	return &sdk.Implementation{Name: identity.ProductName, Version: clientProtocolVersion}
}

const clientProtocolVersion = "v0.1.0"

func newClient(changed func(context.Context, *sdk.ToolListChangedRequest)) *sdk.Client {
	return sdk.NewClient(clientImplementation(), &sdk.ClientOptions{ToolListChangedHandler: changed})
}

func (c *connections) find(name mcpserver.ID) *server {
	for _, configuredServer := range c.servers {
		if configuredServer.name() == name {
			return configuredServer
		}
	}
	return nil
}

func (c *connections) current(name mcpserver.ID, session *sdk.ClientSession, catalogVersion uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	current := c.verifiedCatalogLocked(name)
	return current != nil && current.session == session && current.verifiedCatalogVersion == catalogVersion
}

func (c *connections) admitsUserTool(source Executable, invocation toolcontract.Invocation) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	current := c.verifiedCatalogLocked(source.config.ID())
	if current == nil || current.session != source.session {
		return false
	}
	if current.verifiedCatalogVersion == source.catalogVersion {
		return true
	}
	for _, candidate := range current.tools {
		if source.reference == candidate.reference && source.sameDispatchContract(candidate, invocation) {
			return true
		}
	}
	return false
}

func (c *connections) verifiedCatalogLocked(name mcpserver.ID) *server {
	configuredServer := c.find(name)
	if c.closed || configuredServer == nil || configuredServer.session == nil {
		return nil
	}
	owned := c.sessions[configuredServer.session]
	if owned == nil || owned.close != nil || owned.catalogVersion != configuredServer.verifiedCatalogVersion {
		return nil
	}
	return configuredServer
}

func (c *connections) ownSessionLocked(session *sdk.ClientSession, cleanup sessionCleanup) error {
	if session == nil {
		return nil
	}
	var err error
	if c.sessions[session] == nil {
		if c.callbacks != nil {
			err = c.callbacks.AdmitSession(session)
		}
		owned := &ownedSession{toolChanges: make(chan struct{}, 1), closeFn: func() error {
			if c.callbacks != nil {
				c.callbacks.RevokeSession(session)
			}
			return retireSession(session, cleanup)
		}}
		c.trackSessionLocked(session, owned)
	}
	return err
}

func (c *connections) trackSessionLocked(session *sdk.ClientSession, owned *ownedSession) {
	owned.end = &sessionEnd{done: make(chan struct{})}
	c.sessions[session] = owned
	c.observers.Add(1)
	go c.observeSessionEnd(session, owned)
}

func retireSession(session *sdk.ClientSession, cleanup sessionCleanup) (err error) {
	defer func() { err = errors.Join(err, cleanup()) }()
	err = session.Close()
	// A canceled command that exits cleanly makes exec.Cmd.Wait return
	// context.Canceled. Cleanup still verifies process-group termination.
	if errors.Is(err, context.Canceled) {
		err = nil
	}
	if _, exited := errors.AsType[*exec.ExitError](err); exited {
		err = nil
	}
	return err
}

var ErrUnavailable = errors.New("mcp: exact backend connection is unavailable")

// Re-reading current selections would retarget a waiting execution after a
// collaborator changed its own selection.
func (c *connections) activation(session *sdk.ClientSession) (plugin.Activation, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	owned := c.sessions[session]
	if c.closed || owned == nil || owned.close != nil || owned.managed == nil {
		return plugin.Activation{}, ErrUnavailable
	}
	return owned.managed.activation, nil
}

func (c *connections) serviceSession(ctx context.Context, current mcpserver.Server) (*sdk.ClientSession, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.cancellationErr(ctx); err != nil {
		return nil, err
	}
	configured := c.find(current.ID())
	if c.closed || configured == nil || configured.session == nil || !configured.config.SameConnection(current) {
		return nil, ErrUnavailable
	}
	return configured.session, nil
}

func (c *connections) waitSession(ctx context.Context, current mcpserver.Server) (*sdk.ClientSession, error) {
	for {
		c.mu.Lock()
		if err := c.cancellationErr(ctx); err != nil {
			c.mu.Unlock()
			return nil, err
		}
		if c.closed {
			c.mu.Unlock()
			return nil, ErrUnavailable
		}
		configured := c.find(current.ID())
		if configured == nil {
			c.mu.Unlock()
			return nil, ErrUnavailable
		}
		if configured.session != nil && configured.config.SameConnection(current) {
			session := configured.session
			c.mu.Unlock()
			return session, nil
		}
		attempt := configured.attempt
		c.mu.Unlock()
		if attempt == nil {
			return nil, ErrUnavailable
		}
		select {
		case <-ctx.Done():
			return nil, frame.ContextError(ctx)
		case <-c.lifetime.Done():
			return nil, frame.ContextError(c.lifetime)
		case <-attempt.done:
			if attempt.err != nil {
				return nil, errors.Join(ErrUnavailable, attempt.err)
			}
		}
	}
}

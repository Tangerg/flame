package mcp

import (
	"context"
	"errors"
	"os/exec"
	"sync"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/identity"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/go-sdk/auth"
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

	oauth auth.OAuthHandler

	attempt *attempt
	// Every successor must join the same retirement, including after supersession.
	retiring *sessionCloseAttempt
}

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

func (s *server) status() mcpserver.ConnectionStatus {
	return mcpserver.ConnectionStatus{Server: s.id, State: s.connectionState(), Failure: s.failure, ToolCount: len(s.tools)}
}

func (s *server) clearConnection() {
	s.session, s.tools, s.unavailable, s.failure = nil, nil, "", ""
}

func (s *server) markConnected(session *sdk.ClientSession, tools []Executable, version uint64) {
	for index := range tools {
		tools[index].catalogVersion = version
	}
	s.verifiedCatalogVersion = version
	s.clearConnection()
	s.session, s.tools = session, tools
}

func (s *server) fail(cause error, step mcpserver.ConnectionFailure) {
	s.clearConnection()
	s.unavailable, s.failure = failedAt(step, cause)
	if s.unavailable == mcpserver.ConnectionNeedsAuth {
		s.oauth = nil
	}
}

// failedAt says what a connection that ended at a step means for its server. Some
// causes say more than the step.
func failedAt(step mcpserver.ConnectionFailure, cause error) (mcpserver.ConnectionState, mcpserver.ConnectionFailure) {
	switch {
	case errors.Is(cause, mcpapp.ErrAuthorizationDenied), errors.Is(cause, mcpapp.ErrAuthorizationExpired):
		return mcpserver.ConnectionFailed, mcpserver.FailureAuthorization
	case errors.Is(cause, mcpserver.ErrAuthorizationRequired):
		return mcpserver.ConnectionNeedsAuth, ""
	case errors.Is(cause, errStaticAuthorizationRejected):
		return mcpserver.ConnectionFailed, mcpserver.FailureConfiguration
	case errors.Is(cause, errNoAnswer):
		return mcpserver.ConnectionFailed, mcpserver.FailureTimeout
	default:
		return mcpserver.ConnectionFailed, step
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
	close          *sessionCloseAttempt
	ended          error
	toolChanges    chan struct{}
	catalogVersion uint64
	cancelTools    context.CancelFunc
}

type connections struct {
	authorizationReady func(mcpserver.ID)
	lifetime           context.Context
	mu                 sync.Mutex
	servers            []*server
	client             *sdk.Client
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

const clientProtocolVersion = "v0.1.0"

func newClient(changed func(context.Context, *sdk.ToolListChangedRequest)) *sdk.Client {
	// One admitted external invocation permits one call, including under load shedding.
	client := sdk.NewClient(&sdk.Implementation{Name: identity.ProductName, Version: clientProtocolVersion}, &sdk.ClientOptions{
		ToolListChangedHandler: changed,
		MultiRoundTrip:         &sdk.MultiRoundTripOptions{Disabled: true},
	})
	client.AddSendingMiddleware(markUnanswered)
	return client
}

func (c *connections) find(name mcpserver.ID) *server {
	for _, configuredServer := range c.servers {
		if configuredServer.id == name {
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
	current := c.verifiedCatalogLocked(source.server.ID())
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
	if c.sessions[session] == nil {
		owned := &ownedSession{toolChanges: make(chan struct{}, 1), closeFn: func() error { return retireSession(session, cleanup) }}
		c.trackSessionLocked(session, owned)
	}
	return nil
}

func (c *connections) trackSessionLocked(session *sdk.ClientSession, owned *ownedSession) {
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

package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/completion"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/go-sdk/auth"
)

var errSourceWithdrawn = errors.New("mcp: connection source withdrawn")

type connectionPolicy uint8

const (
	replaceConnection connectionPolicy = iota
	keepMatchingConnection
)

type launchSource func(context.Context, mcpserver.Name) (*launch, error)

type launch struct {
	server mcpserver.Server
	oauth  auth.OAuthHandler
}

type connectionPlan struct {
	authorization mcpapp.AuthorizationGrant
	name          mcpserver.Name
	accepts       func(mcpserver.Server) bool
	launch        func(*connections, *attempt, *launch) error
	superseded    error
	retainSession bool
}

type attempt struct {
	flow      *oauthFlow
	owner     *connections
	target    *server
	ctx       context.Context
	cancel    context.CancelFunc
	resolve   func(context.Context) (*launch, error)
	plan      connectionPlan
	withdrawn *teardown
	start     chan struct{}
	done      chan struct{}
	once      sync.Once
	err       error
}

func (c *connections) beginConnect(ctx context.Context, target mcpserver.Server, resolve launchSource, policy connectionPolicy) (*attempt, error) {
	target = target.Clone()
	plan := connectionPlan{
		name: target.Name, accepts: target.SameConnection,
		launch: (*connections).configure, superseded: errSourceWithdrawn,
	}
	return c.begin(ctx, plan, resolve, func(current *server) bool {
		if policy == replaceConnection {
			return true
		}
		return current == nil || !current.matchesConnection(target)
	})
}

func (c *connections) beginAuthorize(ctx context.Context, name mcpserver.Name, grant mcpapp.AuthorizationGrant, resolve launchSource) (*attempt, error) {
	if grant.Recipient.IsZero() {
		return nil, errors.New("mcp: authorization requires an admitted recipient")
	}
	return c.begin(ctx, connectionPlan{
		name: name, authorization: grant,
		accepts: func(server mcpserver.Server) bool {
			target, eligible := server.OAuthTarget()
			return eligible && target.Fingerprint() == grant.Recipient
		},
		launch:        (*connections).authorize,
		superseded:    errors.Join(errSourceWithdrawn, mcpserver.ErrOAuthSessionSuperseded),
		retainSession: true,
	}, resolve, nil)
}

func (c *connections) begin(ctx context.Context, plan connectionPlan, resolve launchSource, choose func(*server) bool) (*attempt, error) {
	name := plan.name
	if ctx == nil || resolve == nil {
		return nil, errors.New("mcp: attempt context and configuration source are required")
	}
	if err := name.Validate(); err != nil {
		return nil, fmt.Errorf("mcp: connection server: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, errConnectionsClosed
	}
	if err := c.cancellationErr(ctx); err != nil {
		return nil, err
	}
	target := c.findLocked(name)
	if choose != nil && !choose(target) {
		return nil, nil
	}
	if target == nil {
		target = &server{name: name}
		c.servers = append(c.servers, target)
	}
	if target.attempt != nil {
		target.attempt.cancel()
	}
	ctx, cancelCause := context.WithCancelCause(ctx)
	stopOwner := context.AfterFunc(c.lifetime, func() { cancelCause(c.cancellationErr(ctx)) })
	cancel := func() {
		stopOwner()
		cancelCause(nil)
	}
	next := &attempt{
		owner: c, target: target, ctx: ctx, cancel: cancel,
		resolve: func(ctx context.Context) (*launch, error) { return resolve(ctx, name) },
		plan:    plan,
		start:   make(chan struct{}), done: make(chan struct{}),
	}
	target.attempt = next
	if !plan.retainSession || target.session == nil || !plan.accepts(target.config) {
		if target.session != nil {
			target.retiring = c.retireSessionLocked(target.session)
		}
		next.withdrawn = target.retiring
		target.clearConnection()
		c.publishToolsLocked(name)
	}
	c.attempts.Add(1)
	go next.run()
	return next, nil
}

func (a *attempt) Run() error {
	a.startExecution()
	<-a.done
	return a.err
}

func (a *attempt) startExecution() { a.once.Do(func() { close(a.start) }) }

func (a *attempt) Close() { a.cancel() }

func (a *attempt) run() {
	defer a.owner.attempts.Done()
	defer close(a.done)
	defer a.cancel()
	a.err = a.execute()
	if a.err != nil && !errors.Is(a.err, context.Canceled) {
		slog.ErrorContext(a.ctx, "mcp: connection attempt failed", telemetry.MCPServer(a.target.name.String()), telemetry.Error(a.err))
	}
	c := a.owner
	c.mu.Lock()
	if c.currentAttemptLocked(a) {
		if errors.Is(a.err, errSourceWithdrawn) {
			// Detach by attempt identity; a stale source read cannot remove its successor.
			c.removeLocked(a.target)
		} else {
			c.rejectAttemptLocked(a, a.err, mcpserver.FailureConfiguration)
		}
	}
	c.mu.Unlock()
}

func (a *attempt) execute() (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("mcp: connection attempt panicked: %v\n%s", recovered, debug.Stack())
		}
		if err != nil {
			err = errors.Join(err, a.owner.cancellationErr(a.ctx))
		}
	}()
	select {
	case <-a.ctx.Done():
		return a.owner.cancellationErr(a.ctx)
	case <-a.start:
		return a.connect()
	}
}

func (a *attempt) connect() (err error) {
	c := a.owner
	var closeErr error
	if a.withdrawn != nil {
		if err := completion.Wait(a.ctx, a.withdrawn.done); err != nil {
			return err
		}
		closeErr = a.withdrawn.err
		c.mu.Lock()
		if a.target.retiring == a.withdrawn {
			a.target.retiring = nil
		}
		delete(c.retirements, a.withdrawn)
		c.mu.Unlock()
	}
	if err := c.cancellationErr(a.ctx); err != nil {
		return errors.Join(closeErr, err)
	}
	prepared, err := a.resolve(a.ctx)
	if err != nil {
		return errors.Join(closeErr, err)
	}
	defer func() { err = errors.Join(closeErr, err) }()
	if prepared.server.Name != a.target.name {
		return errors.New("mcp: connection configuration source changed identity")
	}
	if !a.plan.accepts(prepared.server) {
		return a.plan.superseded
	}
	return a.plan.launch(c, a, prepared)
}

func (c *connections) currentAttemptLocked(attempt *attempt) bool {
	return c.findLocked(attempt.target.name) == attempt.target && attempt.target.attempt == attempt
}

func (c *connections) failAttempt(attempt *attempt, cause error, step mcpserver.ConnectionFailure) {
	c.mu.Lock()
	if c.currentAttemptLocked(attempt) {
		c.rejectAttemptLocked(attempt, cause, step)
	}
	c.mu.Unlock()
}

func (c *connections) rejectAttemptLocked(attempt *attempt, cause error, step mcpserver.ConnectionFailure) {
	target := attempt.target
	target.attempt = nil
	if target.session == nil {
		target.fail(cause, step)
		c.publishToolsLocked(target.name)
	}
}

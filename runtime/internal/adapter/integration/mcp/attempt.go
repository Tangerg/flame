package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/completion"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var errSourceWithdrawn = errors.New("mcp: connection source withdrawn")

type connectionPolicy uint8

const (
	replaceConnection connectionPolicy = iota
	keepMatchingConnection
	connectForUse
)

type launchSource func(context.Context, mcpserver.ID, *installedObservation) (*launch, error)

type launch struct {
	server  mcpserver.Server
	oauth   oauthAuthorization
	managed *installedSession
}

type connectionPlan struct {
	id            mcpserver.ID
	accepts       func(mcpserver.Server) bool
	launch        func(*connections, *attempt, *launch) error
	superseded    error
	retainSession bool
}

type attempt struct {
	owner     *connections
	target    *server
	ctx       context.Context
	cancel    context.CancelFunc
	resolve   func(context.Context) (*launch, error)
	plan      connectionPlan
	withdrawn *sessionCloseAttempt
	start     chan struct{}
	done      chan struct{}
	once      sync.Once
	err       error
}

func (c *connections) beginConnect(ctx context.Context, target mcpserver.Server, resolve launchSource, policy connectionPolicy) (*attempt, error) {
	target = target.Clone()
	plan := connectionPlan{
		id: target.ID(), accepts: target.SameConnection,
		launch: (*connections).configure, superseded: errSourceWithdrawn,
	}
	return c.begin(ctx, plan, resolve, func(current *server) (bool, *installedObservation) {
		if policy == replaceConnection {
			return true, nil
		}
		if policy == connectForUse {
			// After the transport ends, the successor retains the original choice of collaborators.
			if current != nil && current.attempt == nil && current.resume != nil && current.config.SameConnection(target) {
				return true, current.resume
			}
			if !target.OnDemand {
				return false, nil
			}
		}
		return current == nil || !current.matchesConnection(target), nil
	})
}

func (c *connections) beginAuthorize(ctx context.Context, name mcpserver.ID, recipient framevalue.Digest, resolve launchSource) (*attempt, error) {
	if recipient.IsZero() {
		return nil, errors.New("mcp: authorization requires an admitted recipient")
	}
	return c.begin(ctx, connectionPlan{
		id: name,
		accepts: func(server mcpserver.Server) bool {
			target, eligible := server.OAuthTarget()
			return eligible && target.Fingerprint() == recipient
		},
		launch:        (*connections).authorize,
		superseded:    errors.Join(errSourceWithdrawn, mcpserver.ErrOAuthSessionSuperseded),
		retainSession: true,
	}, resolve, nil)
}

func (c *connections) begin(ctx context.Context, plan connectionPlan, resolve launchSource, choose func(*server) (bool, *installedObservation)) (*attempt, error) {
	name := plan.id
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
	target := c.find(name)
	var original *installedObservation
	if choose != nil {
		var start bool
		start, original = choose(target)
		if !start {
			return nil, nil
		}
	}
	if target == nil {
		target = &server{id: name}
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
	attempt := &attempt{
		owner: c, target: target, ctx: ctx, cancel: cancel,
		resolve: func(ctx context.Context) (*launch, error) { return resolve(ctx, name, original) },
		plan:    plan,
		start:   make(chan struct{}), done: make(chan struct{}),
	}
	target.attempt = attempt
	if !plan.retainSession || target.session == nil || !plan.accepts(target.config) {
		if target.session != nil {
			target.retiring = c.retireSessionLocked(target.session)
		}
		attempt.withdrawn = target.retiring
		target.clearConnection()
		c.publishToolsLocked(name)
	}
	c.attempts.Add(1)
	go attempt.run()
	return attempt, nil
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
		slog.ErrorContext(a.ctx, "mcp: connection attempt failed", telemetry.MCPServer(a.target.id.String()), telemetry.Error(a.err))
	}
	c := a.owner
	c.mu.Lock()
	if c.currentAttempt(a) {
		if errors.Is(a.err, errSourceWithdrawn) {
			// Detach by attempt identity; a stale source read cannot remove its successor.
			c.removeLocked(a.target)
		} else {
			c.rejectAttemptLocked(a, mcpserver.FailureConfiguration, a.err)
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
	defer func() {
		if prepared.managed != nil {
			err = errors.Join(err, prepared.managed.close())
		}
		err = errors.Join(closeErr, err)
	}()
	if prepared.server.ID() != a.target.id {
		return errors.New("mcp: connection configuration source changed identity")
	}
	if !a.plan.accepts(prepared.server) {
		return a.plan.superseded
	}
	return a.plan.launch(c, a, prepared)
}

func (c *connections) currentAttempt(attempt *attempt) bool {
	return c.find(attempt.target.id) == attempt.target && attempt.target.attempt == attempt
}

func (c *connections) failAttempt(attempt *attempt, failure mcpserver.ConnectionFailure, cause error) {
	c.mu.Lock()
	if c.currentAttempt(attempt) {
		c.rejectAttemptLocked(attempt, failure, cause)
	}
	c.mu.Unlock()
}

func (c *connections) rejectAttemptLocked(attempt *attempt, failure mcpserver.ConnectionFailure, cause error) {
	target := attempt.target
	target.attempt = nil
	if target.session == nil {
		target.markFailed(failure, cause)
		c.publishToolsLocked(target.id)
	}
}

package backend

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"

	framehost "github.com/Tangerg/frame/runtime/host"
	frametransport "github.com/Tangerg/frame/runtime/transport"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type policy uint8

const (
	replace policy = iota
	keepMatching
	// forUse starts only what a call needs: a successor of an ended instance,
	// or an on-demand backend that is not connected.
	forUse
)

type attempt struct {
	owner  *Backends
	entry  *entry
	target mcpserver.Server
	resume *instance
	// The slot remains occupied until Frame releases all original holds.
	retiring *instance
	ctx      context.Context
	cancel   context.CancelFunc
	start    chan struct{}
	done     chan struct{}
	once     sync.Once
	err      error
}

func (a *attempt) Run() error {
	a.startExecution()
	<-a.done
	return a.err
}

func (a *attempt) Close() { a.cancel() }

func (a *attempt) startExecution() { a.once.Do(func() { close(a.start) }) }

func (b *Backends) begin(ctx context.Context, target mcpserver.Server, policy policy) (mcpapp.Attempt, error) {
	b.mu.Lock()
	started, retired, err := b.beginLocked(ctx, target, policy)
	b.mu.Unlock()
	if err != nil || started == nil {
		return nil, errors.Join(err, b.retire(retired))
	}
	return started, b.retire(retired)
}

// beginLocked returns the attempt the caller drives, if any, and the instance
// it retires outside the lock.
func (b *Backends) beginLocked(ctx context.Context, target mcpserver.Server, policy policy) (*attempt, *instance, error) {
	if b.closed {
		return nil, nil, errClosed
	}
	if err := frame.ContextError(ctx); err != nil {
		return nil, nil, err
	}
	current := b.entryLocked(target.ID())
	var resume *instance
	switch policy {
	case keepMatching:
		if current.attempt != nil && current.attempt.target.SameConnection(target) || current.live != nil && current.live.server.SameConnection(target) {
			return nil, nil, nil
		}
	case forUse:
		if current.attempt != nil {
			return current.attempt, nil, nil
		}
		if current.resume != nil && current.resume.server.SameConnection(target) {
			resume = current.resume
		}
		if current.live != nil || resume == nil && !target.OnDemand {
			current.refused = true
			return nil, nil, nil
		}
	}
	retired := current.withdrawLocked()
	attemptCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(b.config.Lifetime.Context(), cancel)
	started := &attempt{
		owner: b, entry: current, target: target.Clone(), resume: resume, retiring: cmp.Or(retired, current.resume),
		ctx: attemptCtx, cancel: func() { stop(); cancel() },
		start: make(chan struct{}), done: make(chan struct{}),
	}
	current.attempt, current.failure, current.cause = started, "", nil
	b.publishLocked(target.ID())
	b.attempts.Add(1)
	go started.run()
	return started, retired, nil
}

func (a *attempt) run() {
	defer a.owner.attempts.Done()
	defer close(a.done)
	defer a.cancel()
	live, failure, err := a.execute()
	a.err = err
	if err != nil && !errors.Is(err, context.Canceled) {
		slog.ErrorContext(a.ctx, "backend: connection attempt failed", telemetry.MCPServer(a.target.ID().String()), telemetry.Error(err))
	}
	b := a.owner
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.entries[a.target.ID()] != a.entry || a.entry.attempt != a {
		return
	}
	a.entry.attempt = nil
	if err == nil {
		a.entry.live, a.entry.resume = live, nil
		b.watchers.Add(1)
		go b.watch(a.entry, live)
		b.publishLocked(a.target.ID())
		b.answerLocked(a.entry, live.answers)
		a.entry.refused = false
		return
	}
	if errors.Is(err, errSourceWithdrawn) {
		delete(b.entries, a.target.ID())
	} else {
		a.entry.failure, a.entry.cause = failure, err
	}
	b.publishLocked(a.target.ID())
	b.answerLocked(a.entry, nil)
	a.entry.refused = true
}

func (a *attempt) execute() (live *instance, failure mcpserver.ConnectionFailure, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			live, failure, err = nil, mcpserver.FailureConnection, fmt.Errorf("backend: connection attempt panicked: %v\n%s", recovered, debug.Stack())
		}
	}()
	select {
	case <-a.ctx.Done():
		return nil, mcpserver.FailureConnection, frame.ContextError(a.ctx)
	case <-a.start:
	}
	return a.connect(a.ctx)
}

func (a *attempt) connect(ctx context.Context) (_ *instance, _ mcpserver.ConnectionFailure, err error) {
	b := a.owner
	if err := b.awaitReady(ctx); err != nil {
		return nil, mcpserver.FailureConnection, err
	}
	if a.retiring != nil {
		if err := b.config.Host.WaitInstanceRetired(ctx, a.retiring.ID); err != nil {
			return nil, mcpserver.FailureConnection, err
		}
	}
	id := a.target.ID()
	server, found, err := b.config.Servers.Definition(ctx, id)
	if err != nil {
		return nil, mcpserver.FailureConfiguration, err
	}
	if !found || !server.Enabled {
		return nil, mcpserver.FailureConfiguration, errSourceWithdrawn
	}
	if !a.target.SameConnection(server) {
		return nil, mcpserver.FailureConfiguration, errSourceWithdrawn
	}
	var plan framehost.BindingPlan
	var lease *Lease
	if a.resume != nil {
		plan = a.resume.plan
	} else if plan, err = b.config.Plans.BackendPlan(ctx, id); err == nil {
		err = b.restoreRetained(ctx, plan)
	}
	if err == nil {
		lease, err = b.borrowPlan(ctx, id, plan)
	}
	if err != nil {
		return nil, mcpserver.FailureConnection, err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	tools, err := lease.tools(ctx, server)
	if err != nil {
		return nil, mcpserver.FailureToolDiscovery, err
	}
	live := &instance{InstanceRef: lease.process, plan: plan, activation: lease.activation, server: server, answers: b.answersOf(lease.release, id.Name())}
	for _, tool := range tools {
		tool.instance = live
		live.tools = append(live.tools, tool)
	}
	return live, "", nil
}

// Cancellation withdraws the catalog immediately. Waiting for retirement
// here would leave a dead process listed while callers still hold its Use.
func (b *Backends) watch(current *entry, live *instance) {
	defer b.watchers.Done()
	select {
	case <-b.config.Lifetime.Context().Done():
		return
	case <-live.Withdrawn:
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.entries[current.id] == current {
		b.endWithdrawnLocked(current)
	}
}

// endWithdrawnLocked makes room for the successor of an instance that ended. A
// caller that saw the end first does not wait for the watcher.
func (b *Backends) endWithdrawnLocked(current *entry) {
	if current == nil || current.live == nil {
		return
	}
	select {
	case <-current.live.Withdrawn:
	default:
		return
	}
	current.live, current.resume = nil, current.live
	current.failure, current.cause = mcpserver.FailureConnection, errInstanceEnded
	b.publishLocked(current.id)
}

func (b *Backends) awaitReady(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return frame.ContextError(ctx)
	case <-b.config.Ready:
		return nil
	}
}

// restoreRetained recovers the original waiting work on these units before a
// fresh catalog may occupy them. Execution checkpoints own those graphs.
func (b *Backends) restoreRetained(ctx context.Context, plan framehost.BindingPlan) error {
	binding, err := plan.Snapshot()
	if err != nil {
		return plugins.FrameworkError(err)
	}
	units := make([]frame.UnitRef, len(binding.Units))
	for index, unit := range binding.Units {
		units[index] = unit.Source
	}
	retained, err := b.config.Permission.bindings.RetainedBindingsForUnits(ctx, units)
	if err != nil {
		return err
	}
	for _, accepted := range retained {
		original, err := plugin.NewActivation(accepted)
		if err != nil {
			return err
		}
		if err := b.restoreOriginal(ctx, original); err != nil {
			return err
		}
	}
	return plugins.FrameworkError(b.awaitRetired(ctx, binding))
}

func (b *Backends) restoreOriginal(ctx context.Context, original plugin.Activation) error {
	use, err := b.acquireOriginal(ctx, original)
	if errors.Is(err, errBindingNotAccepted) {
		return nil
	}
	if err != nil {
		// Cleanup can report cancellation while the original wait and owner are live.
		interrupted := errors.Join(frame.ContextError(ctx), frame.ContextError(b.config.Lifetime.Context()), b.config.Host.Admission().RecoveryError())
		cause := plugins.FrameworkError(err)
		return &restorationFailure{binding: original.Identity(), refused: interrupted == nil && restorationRefused(cause), cause: errors.Join(cause, interrupted)}
	}
	_, err = use.Close(context.WithoutCancel(ctx))
	return err
}

func (b *Backends) awaitRetired(ctx context.Context, binding framehost.BindingSnapshot) error {
	for _, unit := range binding.Units {
		if err := b.config.Host.WaitUnitDrain(ctx, "", unit.Source.InstallationID, unit.Source.UnitID); err != nil {
			return err
		}
	}
	return nil
}

type restorationFailure struct {
	binding framevalue.Digest
	refused bool
	cause   error
}

func (e *restorationFailure) Error() string {
	return "backend: restore original binding: " + e.cause.Error()
}

func (e *restorationFailure) Unwrap() error { return e.cause }

func restorationRefused(cause error) bool {
	switch {
	case errors.Is(cause, framehost.ErrFenced), errors.Is(cause, framehost.ErrRecoveryRequired), errors.Is(cause, frame.ErrUnconfirmedRelease):
		return false
	default:
		// After Prepare, a lost reply leaves the outcome unknown.
		return errors.Is(cause, frame.ErrProcessUnavailable) || errors.Is(cause, frametransport.ErrHandshake) || errors.Is(cause, frame.ErrContractMismatch) ||
			errors.Is(cause, plugin.ErrUnavailable) || errors.Is(cause, plugin.ErrStale)
	}
}

// RestorationFailure reports whether the backend's last attempt definitely
// refused to restore the original binding.
func (b *Backends) RestorationFailure(id mcpserver.ID, activation plugin.Activation) (definite bool, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	current := b.entries[id]
	if current == nil || current.live != nil || current.attempt != nil {
		return false, nil
	}
	failure, found := errors.AsType[*restorationFailure](current.cause)
	if !found || failure.binding != activation.Identity() {
		return false, nil
	}
	return failure.refused, current.cause
}

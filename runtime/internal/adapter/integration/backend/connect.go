package backend

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/samber/lo"
)

// instance is one started process of a backend. What it is does not change:
// another release, configuration or collaborator takes another instance.
type instance struct {
	framehost.InstanceRef
	// plan names the running process, so a borrow never starts another one.
	plan    framehost.BindingPlan
	root    frame.UnitRef
	release plugin.Release
	server  mcpserver.Server
	actor   operation.Actor
	tools   []Tool
	answers []invalidation.Resource
}

func (i *instance) ended() bool {
	select {
	case <-i.Withdrawn:
		return true
	default:
		return false
	}
}

// errReplaced ends an attempt whose plugins changed or that another attempt
// replaced. It says nothing about the backend.
var errReplaced = fmt.Errorf("backend: the connection attempt was replaced: %w", context.Canceled)

type attempt struct {
	owner *Backends
	entry *entry
	graph *plugins.Graph
	// previous can still be leaving the slot.
	previous *attempt
	// over belongs to the lock of the owner. It is set when the attempt ended or
	// was replaced.
	over   bool
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	// live and err are the end of the attempt once done closes.
	live *instance
	err  error
}

func (a *attempt) Run() error {
	<-a.done
	return a.err
}

func (a *attempt) Close() { a.cancel() }

// title is what people call the plugin.
func (a *attempt) title() string { return a.graph.Installation().Selected.Label().Title }

func (b *Backends) beginLocked(ctx context.Context, current *entry, graph *plugins.Graph) *attempt {
	attemptCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(b.config.Lifetime.Context(), cancel)
	started := &attempt{
		owner: b, entry: current, graph: graph, previous: current.attempt,
		ctx: attemptCtx, cancel: func() { stop(); cancel() }, done: make(chan struct{}),
	}
	current.attempt, current.failure = started, ""
	b.publishLocked(current.id)
	b.attempts.Add(1)
	go started.run()
	return started
}

func (a *attempt) run() {
	b := a.owner
	defer b.attempts.Done()
	defer close(a.done)
	defer a.cancel()
	if a.previous != nil {
		<-a.previous.done
		a.previous = nil
	}
	live, failure, err := a.connect()
	if err != nil && a.ctx.Err() == nil {
		// A plugin that changed meanwhile can be the reason. Then this attempt is
		// replaced and did not fail.
		err = errors.Join(err, b.follow(a.ctx))
	}
	a.publish(live, failure, err)
	if a.err == nil {
		return
	}
	// Nothing else knows the process that an attempt without success started.
	if err := b.vacate(a.graph.Unit()); err != nil {
		a.err = errors.Join(a.err, err)
	}
	if !errors.Is(a.err, context.Canceled) {
		slog.ErrorContext(a.ctx, "backend: connection attempt failed", telemetry.MCPServer(a.entry.id.String()), telemetry.Error(a.err))
	}
}

func (a *attempt) publish(live *instance, failure mcpserver.ConnectionFailure, err error) {
	b, current := a.owner, a.entry
	b.mu.Lock()
	defer b.mu.Unlock()
	if a.over {
		a.err = errReplaced
		return
	}
	a.over, a.live, a.err = true, live, err
	if err != nil {
		current.failure, current.refused = failure, true
		b.publishLocked(current.id)
		b.answerLocked(current, nil)
		return
	}
	current.live = live
	b.watchers.Add(1)
	go b.watch(current, live)
	b.publishLocked(current.id)
	b.answerLocked(current, live.answers)
	current.refused = false
}

func waitFor(ctx context.Context, event <-chan struct{}) error {
	select {
	case <-ctx.Done():
		return frame.ContextError(ctx)
	case <-event:
		return nil
	}
}

func (a *attempt) connect() (live *instance, failure mcpserver.ConnectionFailure, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			live, failure, err = nil, mcpserver.FailureConnection, fmt.Errorf("backend: connection attempt panicked: %v\n%s", recovered, debug.Stack())
		}
	}()
	b, ctx := a.owner, a.ctx
	snapshot, name := a.graph.Installation(), a.entry.id.Name()
	actor, server, err := backendActor(b.config.Packages, snapshot, name)
	if err != nil {
		return nil, mcpserver.FailureConfiguration, err
	}
	started := &instance{
		root: a.graph.Unit(), release: snapshot.Selected, server: server, actor: actor,
		answers: b.answersOf(snapshot.Selected, name),
	}
	if started.plan, err = a.activate(ctx); err != nil {
		return nil, mcpserver.FailureConnection, err
	}
	lease, err := b.borrow(ctx, started)
	if err != nil {
		return nil, mcpserver.FailureConnection, err
	}
	defer lease.Release(ctx)
	if started.InstanceRef, err = lease.use.RootInstance(ctx, started.root); err != nil {
		return nil, mcpserver.FailureConnection, plugins.FrameworkError(err)
	}
	if started.tools, err = lease.listTools(ctx); err != nil {
		return nil, mcpserver.FailureToolDiscovery, err
	}
	return started, "", nil
}

// activate starts the process of the backend with the collaborators that its
// Graph names.
func (a *attempt) activate(ctx context.Context) (framehost.BindingPlan, error) {
	b, none := a.owner, framehost.BindingPlan{}
	if err := waitFor(ctx, b.config.Ready); err != nil {
		return none, err
	}
	// Each collaborator has an entry of its own. A process that only this Graph
	// knew would outlive a change of its own collaborators.
	for _, collaborator := range a.graph.Collaborators() {
		if _, err := b.await(ctx, collaborator); err != nil {
			return none, fmt.Errorf("start %s: %w", collaborator, err)
		}
	}
	if err := b.vacate(a.graph.Unit()); err != nil {
		return none, err
	}
	plan, err := a.graph.Plan(ctx, b.config.Host)
	if err != nil {
		return none, err
	}
	if err := b.awaitRetired(ctx, plan); err != nil {
		return none, err
	}
	running, err := b.config.Host.Activate(ctx, plan)
	return running, plugins.FrameworkError(err)
}

// vacate ends every instance in the slot of a unit. One that a canceled attempt
// started or that came up with a consumer has no entry.
func (b *Backends) vacate(unit frame.UnitRef) error {
	for _, id := range b.occupants(unit) {
		if err := b.retireInstance(id); err != nil {
			return plugins.FrameworkError(err)
		}
	}
	return nil
}

func (b *Backends) occupants(unit frame.UnitRef) []string {
	return lo.FilterMap(b.config.Host.Observations(), func(observed framehost.InstanceObservation, _ int) (string, bool) {
		return observed.ID, observed.Source.InstallationID == unit.InstallationID && observed.Source.UnitID == unit.UnitID
	})
}

func (b *Backends) awaitRetired(ctx context.Context, plan framehost.BindingPlan) error {
	binding, err := plan.Snapshot()
	if err != nil {
		return plugins.FrameworkError(err)
	}
	for _, unit := range binding.Units {
		if err := b.config.Host.WaitUnitDrain(ctx, "", unit.Source.InstallationID, unit.Source.UnitID); err != nil {
			return err
		}
	}
	return nil
}

// watch withdraws the Tools of an instance as soon as it ends. Its callers can
// hold their Use for longer.
func (b *Backends) watch(current *entry, live *instance) {
	defer b.watchers.Done()
	ctx := b.config.Lifetime.Context()
	if waitFor(ctx, live.Withdrawn) != nil {
		return
	}
	// Frame ends an instance whose plugins changed, too. That is no failure.
	if err := b.follow(ctx); err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "backend: the plugins could not be read after an instance ended", telemetry.MCPServer(current.id.String()), telemetry.Error(err))
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.endWithdrawnLocked(current)
}

// endWithdrawnLocked makes room for the successor of an instance that ended. A
// caller that saw the end first does not wait for the watcher.
func (b *Backends) endWithdrawnLocked(current *entry) {
	if current.live == nil || !current.live.ended() {
		return
	}
	current.live, current.failure = nil, mcpserver.FailureConnection
	b.publishLocked(current.id)
}

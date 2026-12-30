package backend

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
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
	// distributed says that the distribution supplied the release.
	distributed bool
	actor       operation.Actor
	tools       []Tool
	profiles    sync.Map // profileKey -> modelprovider.Profile
	answers     []invalidation.Resource
	// lifetime ends with the process.
	lifetime frame.Lifetime
}

func (i *instance) ended() bool {
	select {
	case <-i.Withdrawn:
		return true
	default:
		return false
	}
}

// failed reports whether an ended instance ended on its own. Frame marks one that
// ended with a collaborator as stale, and closes one that it retired.
func (i *instance) failed() bool {
	cause := context.Cause(i.lifetime.Context())
	return cause != nil && !errors.Is(cause, framehost.ErrStaleBinding) && !errors.Is(cause, frame.ErrClosed)
}

// errReplaced ends an attempt whose plugins changed or that another attempt
// replaced. It says nothing about the backend.
var errReplaced = fmt.Errorf("backend: the connection attempt was replaced: %w", context.Canceled)

const startTimeout = 30 * time.Second

type attempt struct {
	owner    *Backends
	entry    *entry
	graph    *plugins.Graph
	previous <-chan struct{}
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	// live and err are the end of the attempt once done closes.
	live *instance
	err  error
}

func (b *Backends) beginLocked(current *entry, graph *plugins.Graph) *attempt {
	ctx, cancel := context.WithCancel(b.config.Lifetime.Context())
	started := &attempt{
		owner: b, entry: current, graph: graph, previous: current.settled,
		ctx: ctx, cancel: cancel, done: make(chan struct{}),
	}
	current.graph, current.pending, current.settled = graph, started, started.done
	b.publishLocked()
	b.attempts.Go(started.run)
	return started
}

func (a *attempt) run() {
	if a.previous != nil {
		<-a.previous
	}
	a.settle()
	// On the first start eager consumers already join this attempt. Only a
	// successor can have consumers that ended with its predecessor.
	if a.err != nil || a.previous == nil {
		return
	}
	ctx := a.owner.config.Lifetime.Context()
	if err := a.owner.resume(ctx, a.entry.id); err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "backend: the backends that depend on a started one could not follow it", telemetry.InstallationID(a.entry.id), telemetry.Error(err))
	}
}

func (a *attempt) settle() {
	b := a.owner
	defer close(a.done)
	defer a.cancel()
	live, err := a.connect()
	if err != nil && a.ctx.Err() == nil {
		// A plugin that changed meanwhile can be the reason. Then this attempt is
		// replaced and did not fail.
		err = errors.Join(err, b.follow(a.ctx))
	}
	a.publish(live, err)
	if a.err == nil {
		return
	}
	// Nothing else knows the process that an attempt without success started.
	if err := b.vacate(a.graph.Unit()); err != nil {
		a.err = errors.Join(a.err, err)
	}
	if !errors.Is(a.err, context.Canceled) {
		slog.ErrorContext(a.ctx, "backend: could not start", telemetry.InstallationID(a.entry.id), telemetry.Error(a.err))
	}
}

func (a *attempt) publish(live *instance, err error) {
	b, current := a.owner, a.entry
	b.mu.Lock()
	defer b.mu.Unlock()
	if current.pending != a {
		a.err = errReplaced
		return
	}
	current.pending = nil
	a.live, a.err = live, err
	if err != nil {
		current.refused = true
		b.publishLocked()
		b.answerLocked(current, nil)
		return
	}
	current.live = live
	b.watchers.Add(1)
	go b.watch(current, live)
	b.publishLocked()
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

func (a *attempt) connect() (live *instance, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			live, err = nil, fmt.Errorf("backend: the attempt to start it panicked: %v\n%s", recovered, debug.Stack())
		}
	}()
	b, ctx := a.owner, a.ctx
	release := a.graph.Installation().Selected
	actor, err := backendActor(a.graph.Installation())
	if err != nil {
		return nil, err
	}
	started := &instance{
		root: a.graph.Unit(), release: release, actor: actor, answers: b.answersOf(release),
		distributed: a.graph.Installation().Installation.DistributionEntry() != "",
	}
	plan, err := a.plan(ctx)
	if err != nil {
		return nil, err
	}
	// All callers share this attempt. Bound the backend's own startup,
	// after its dependencies are ready and the previous instance has drained.
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	if started.plan, err = b.config.Host.Activate(ctx, plan); err != nil {
		return nil, plugins.FrameworkError(err)
	}
	lease, err := b.borrow(ctx, started)
	if err != nil {
		return nil, err
	}
	defer lease.Release(ctx)
	if started.InstanceRef, err = lease.use.RootInstance(ctx, started.root); err != nil {
		return nil, plugins.FrameworkError(err)
	}
	started.lifetime = b.config.Processes.lifetime(started.ID)
	if started.tools, err = lease.listTools(ctx); err != nil {
		return nil, fmt.Errorf("list its tools: %w", err)
	}
	return started, nil
}

func (a *attempt) plan(ctx context.Context) (framehost.BindingPlan, error) {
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
	return plan, nil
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
		slog.WarnContext(ctx, "backend: the plugins could not be read after an instance ended", telemetry.InstallationID(current.id), telemetry.Error(err))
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
	if !current.live.failed() {
		current.graph = nil
	}
	current.live = nil
	b.publishLocked()
}

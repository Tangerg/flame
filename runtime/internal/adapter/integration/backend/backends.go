package backend

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/samber/lo"
)

var (
	ErrUnavailable     = errors.New("backend: exact backend instance is unavailable")
	errClosed          = fmt.Errorf("backend: backends are closed: %w", ErrUnavailable)
	errSourceWithdrawn = errors.New("backend: backend source withdrawn")
	errInstanceEnded   = errors.New("backend: backend instance ended")
)

type backendPlans interface {
	BackendPlan(context.Context, mcpserver.ID) (framehost.BindingPlan, error)
}

type serverRegistry interface {
	Definition(context.Context, mcpserver.ID) (mcpserver.Server, bool, error)
	Dispatchable(context.Context, mcpserver.ID) (mcpserver.Server, bool, error)
}

// ToolPreparation captures what one installed Tool call carries besides its
// arguments: the Run's context and the host services only that call grants.
// A non-nil release runs once the call settles.
type ToolPreparation func(ctx context.Context, selected plugin.Release, server mcpserver.ServerName, tool string) (_ pluginsdk.ToolContext, scoped []frame.Implementation, release func() error, _ error)

type Config struct {
	Host          framehost.Host
	Plans         backendPlans
	Servers       serverRegistry
	Installations plugins.Store
	Packages      installedPackages
	Permission    *CatalogPermission
	Grants        *Grants
	Lifetime      frame.Lifetime
	// Ready closes once Frame has recovered the bindings retained work still owns.
	Ready <-chan struct{}
	// SelectionResources names the client reads that resolve a role's live source.
	SelectionResources func(role string) []invalidation.Resource
	Publish            invalidation.Publish
}

// Backends owns each installed backend's live Frame instance, its connection
// status and its Tool catalog. Frame owns the instance's process and
// retirement; every call leases the exact instance it captured.
type Backends struct {
	config   Config
	mu       sync.Mutex
	entries  map[mcpserver.ID]*entry
	sink     func([]Tool) bool
	prepare  ToolPreparation
	closed   bool
	attempts sync.WaitGroup
	watchers sync.WaitGroup
}

type entry struct {
	id      mcpserver.ID
	attempt *attempt
	live    *instance
	// resume is the ended instance whose collaborators a successor keeps.
	resume  *instance
	failure mcpserver.ConnectionFailure
	cause   error
	// answers are the client reads that find their source here. An ended
	// instance keeps them: a call starts its successor.
	answers []invalidation.Resource
	// refused records that a call was turned away since a source last arrived.
	refused bool
}

type instance struct {
	framehost.InstanceRef
	plan       framehost.BindingPlan
	activation plugin.Activation
	server     mcpserver.Server
	tools      []Tool
	answers    []invalidation.Resource
}

var _ mcpapp.Realizer = (*Backends)(nil)

func NewBackends(config Config) (*Backends, error) {
	if !config.Host.Valid() || lo.IsNil(config.Plans) || lo.IsNil(config.Servers) || lo.IsNil(config.Installations) || lo.IsNil(config.Packages) ||
		config.Permission == nil || config.Permission.admission != config.Host.Admission() || config.Grants == nil || !config.Lifetime.Valid() || config.Ready == nil || config.SelectionResources == nil || config.Publish == nil {
		return nil, errors.New("backend: backends require the Frame host, registries, permission, grants, lifetime, recovery boundary and notices")
	}
	return &Backends{config: config, entries: map[mcpserver.ID]*entry{}}, nil
}

// SetToolSink publishes every live backend's Tools. The sink runs under the
// Backends lock, so it can only replace the snapshot and report visible changes.
func (b *Backends) SetToolSink(sink func([]Tool) bool, prepare ToolPreparation) error {
	if sink == nil || prepare == nil {
		return errors.New("backend: tool sink and preparation are required")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sink, b.prepare = sink, prepare
	b.publishToolsLocked()
	return nil
}

func (b *Backends) Statuses() []mcpserver.ConnectionStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	statuses := make([]mcpserver.ConnectionStatus, 0, len(b.entries))
	for _, current := range b.sortedLocked() {
		status := mcpserver.ConnectionStatus{Server: current.id}
		switch {
		case current.live != nil:
			status.State, status.ToolCount = mcpserver.ConnectionConnected, len(current.live.tools)
		case current.attempt != nil:
			status.State = mcpserver.ConnectionConnecting
		default:
			status.State, status.Failure = mcpserver.ConnectionFailed, current.failure
		}
		statuses = append(statuses, status)
	}
	return statuses
}

// Start connects every enabled installed backend that is not on demand; an
// on-demand backend connects on first use.
func (b *Backends) Start(servers []mcpserver.Server) error {
	for _, server := range servers {
		if server.ID().Origin().Kind() != mcpserver.OriginInstallation || !server.Enabled || server.OnDemand {
			continue
		}
		b.mu.Lock()
		started, retired, err := b.beginLocked(b.config.Lifetime.Context(), server, keepMatching)
		b.mu.Unlock()
		if err := errors.Join(err, b.retire(retired)); err != nil {
			return err
		}
		if started != nil {
			started.startExecution()
		}
	}
	return nil
}

func (b *Backends) EnsureConnection(ctx context.Context, target mcpserver.Server) (mcpapp.Attempt, error) {
	if target.OnDemand {
		return nil, nil
	}
	return b.begin(ctx, target, keepMatching)
}

func (b *Backends) BeginReconnect(ctx context.Context, target mcpserver.Server) (mcpapp.Attempt, error) {
	return b.begin(ctx, target, replace)
}

func (b *Backends) Refuse(ctx context.Context, id mcpserver.ID, failure mcpserver.ConnectionFailure) error {
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return errClosed
	}
	current := b.entryLocked(id)
	retired := current.withdrawLocked()
	current.failure, current.cause, current.resume = failure, nil, nil
	b.publishLocked(id)
	b.answerLocked(current, nil)
	b.mu.Unlock()
	return b.retire(retired)
}

func (b *Backends) Detach(id mcpserver.ID) error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return errClosed
	}
	var retired *instance
	if current := b.entries[id]; current != nil {
		retired = current.withdrawLocked()
		delete(b.entries, id)
		b.publishLocked(id)
		b.answerLocked(current, nil)
	}
	b.mu.Unlock()
	return b.retire(retired)
}

// Shutdown stops new attempts, retires the live instances and joins the
// attempts and watchers still running.
func (b *Backends) Shutdown(ctx context.Context) error {
	b.mu.Lock()
	var retired []*instance
	if !b.closed {
		b.closed = true
		for _, current := range b.entries {
			retired = append(retired, current.withdrawLocked())
		}
		b.entries = map[mcpserver.ID]*entry{}
		b.publishToolsLocked()
	}
	b.mu.Unlock()
	var retireErr error
	for _, live := range retired {
		retireErr = errors.Join(retireErr, b.retire(live))
	}
	done := make(chan struct{})
	go func() {
		b.attempts.Wait()
		b.watchers.Wait()
		close(done)
	}()
	select {
	case <-ctx.Done():
		return errors.Join(retireErr, frame.ContextError(ctx))
	case <-done:
		return retireErr
	}
}

// sortedLocked keeps the published catalog stable for the model's prompt.
func (b *Backends) sortedLocked() []*entry {
	return slices.SortedFunc(maps.Values(b.entries), func(left, right *entry) int { return left.id.Compare(right.id) })
}

func (b *Backends) entryLocked(id mcpserver.ID) *entry {
	current := b.entries[id]
	if current == nil {
		current = &entry{id: id}
		b.entries[id] = current
	}
	return current
}

// withdrawLocked ends the entry's attempt and returns the live instance the
// caller retires outside the lock.
func (e *entry) withdrawLocked() *instance {
	if e.attempt != nil {
		e.attempt.cancel()
		e.attempt = nil
		e.refused = true
	}
	live := e.live
	e.live = nil
	return live
}

func (b *Backends) retire(retired *instance) error {
	if retired == nil {
		return nil
	}
	err := b.config.Host.RetireInstance(context.Background(), retired.ID)
	if errors.Is(err, framehost.ErrUnavailable) {
		return nil
	}
	return err
}

func (b *Backends) publishLocked(changed mcpserver.ID) {
	b.publishToolsLocked()
	b.config.Publish.Notify(invalidation.ForMCP(changed))
}

func (b *Backends) publishToolsLocked() {
	if b.sink == nil {
		return
	}
	var catalog []Tool
	for _, current := range b.sortedLocked() {
		if current.live != nil {
			catalog = append(catalog, current.live.tools...)
		}
	}
	if b.sink(catalog) {
		b.config.Publish.Notify(invalidation.Notice{Resource: invalidation.Tools})
	}
}

// answerLocked has clients repeat the reads that lost their source, and those
// it turned away before a source arrived. A notice for every new instance would
// restart forever a backend that ends on each read.
func (b *Backends) answerLocked(current *entry, answers []invalidation.Resource) {
	repeated := lo.Without(current.answers, answers...)
	if current.refused {
		repeated = append(repeated, answers...)
	}
	current.answers = answers
	for _, resource := range repeated {
		b.config.Publish.Notify(invalidation.Notice{Resource: resource})
	}
}

func (b *Backends) answersOf(release plugin.Release, server mcpserver.ServerName) []invalidation.Resource {
	var resources []invalidation.Resource
	for _, contribution := range release.Declaration().Contributions {
		if contribution.Server != server {
			continue
		}
		for _, role := range contribution.SelectionRoles() {
			resources = append(resources, b.config.SelectionResources(role)...)
		}
	}
	return lo.Uniq(resources)
}

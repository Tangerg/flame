package backend

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/samber/lo"
)

var (
	errClosed       = fmt.Errorf("%w: the backends of this Runtime are closed", plugin.ErrUnavailable)
	errOtherRelease = fmt.Errorf("%w: the backend runs another release", plugin.ErrStale)
)

type pluginCatalog interface {
	Graphs(context.Context) (plugins.Graphs, error)
}

type Config struct {
	Host     framehost.Host
	Catalog  pluginCatalog
	Packages installedPackages
	// Processes is the driver that the Host starts backends with.
	Processes *Processes
	Grants    *Grants
	Lifetime  frame.Lifetime
	// Ready closes once Frame has recovered.
	Ready <-chan struct{}
	// SelectionResources names the client reads that resolve a role's live source.
	SelectionResources func(role string) []invalidation.Resource
	Publish            invalidation.Publish
}

// Backends owns the running instance of each installed backend, its connection
// status and its Tool catalog. The installed plugins and the user's choices
// between them decide which backends run and with what. Frame owns the process
// of an instance and its retirement.
type Backends struct {
	config Config

	// following is held from a reading of the plugins until every backend agrees
	// with it, so that no reading brings back what a newer one ended.
	following sync.Mutex

	scopeMu sync.Mutex
	scope   framehost.ScopeGrant

	mu       sync.Mutex
	entries  map[mcpserver.ID]*entry
	sink     func([]Tool) bool
	closed   bool
	attempts sync.WaitGroup
	watchers sync.WaitGroup
}

// entry outlives what its backend runs, so that a new attempt can wait until
// the last one has left the slot.
type entry struct {
	id mcpserver.ID
	// attempt is the last one, which can have ended. A live instance and a
	// failure both stem from it.
	attempt *attempt
	live    *instance
	failure mcpserver.ConnectionFailure
	// answers are the client reads that find their source here. An ended
	// instance keeps them: a call starts its successor.
	answers []invalidation.Resource
	// refused records that a call was turned away since a source last arrived.
	refused bool
}

func (e *entry) connecting() bool { return e.attempt != nil && !e.attempt.over }

func (e *entry) idle() bool { return e.live == nil && e.failure == "" && !e.connecting() }

// withdrawLocked ends the running attempt and returns the live instance, which
// the caller retires outside the lock.
func (e *entry) withdrawLocked() *instance {
	if e.connecting() {
		e.attempt.over = true
		e.attempt.cancel()
	}
	live := e.live
	e.live, e.failure = nil, ""
	return live
}

func NewBackends(config Config) (*Backends, error) {
	if !config.Host.Valid() || lo.IsNil(config.Catalog) || lo.IsNil(config.Packages) || config.Processes == nil || config.Grants == nil ||
		!config.Lifetime.Valid() || config.Ready == nil || config.SelectionResources == nil || config.Publish == nil {
		return nil, errors.New("backend: backends require the Frame host, plugin catalog, packages, processes, grants, lifetime, recovery boundary and notices")
	}
	return &Backends{config: config, entries: map[mcpserver.ID]*entry{}}, nil
}

// SetToolSink publishes every live backend's Tools. The sink runs under the
// Backends lock, so it can only replace the snapshot and report visible changes.
func (b *Backends) SetToolSink(sink func([]Tool) bool) error {
	if sink == nil {
		return errors.New("backend: tool sink is required")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sink = sink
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
		case current.connecting():
			status.State = mcpserver.ConnectionConnecting
		case current.failure != "":
			status.State, status.Failure = mcpserver.ConnectionFailed, current.failure
		default:
			continue
		}
		statuses = append(statuses, status)
	}
	return statuses
}

// Pending names a backend of one of the releases that is starting or could not
// start. Its next use tries again, so work that waits need not.
func (b *Backends) Pending(releases []plugin.Dependency) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, current := range b.sortedLocked() {
		installation, _ := current.id.Origin().Installation()
		if current.live == nil && !current.idle() &&
			slices.ContainsFunc(releases, func(release plugin.Dependency) bool { return release.InstallationID == installation }) {
			return plugin.NotRunning(current.attempt.title(), nil)
		}
	}
	return nil
}

// Follow brings the backends into line with the installed plugins and the
// user's choices between them. It ends every instance that would run with
// something else now, and starts the backends that run before their first use.
func (b *Backends) Follow(ctx context.Context) error {
	b.following.Lock()
	defer b.following.Unlock()
	graphs, err := b.followHeld(ctx)
	if err != nil {
		return err
	}
	eager, err := graphs.Eager()
	for _, id := range eager {
		_, _, started := b.joinHeld(graphs, id)
		err = errors.Join(err, started)
	}
	return err
}

func (b *Backends) follow(ctx context.Context) error {
	b.following.Lock()
	defer b.following.Unlock()
	_, err := b.followHeld(ctx)
	return err
}

func (b *Backends) followHeld(ctx context.Context) (plugins.Graphs, error) {
	graphs, err := b.config.Catalog.Graphs(ctx)
	if err != nil {
		return graphs, err
	}
	var outdated []*instance
	b.mu.Lock()
	for id, current := range b.entries {
		if current.idle() {
			continue
		}
		if graph, err := graphs.Backend(id); err == nil && graph.Equal(current.attempt.graph) {
			continue
		}
		outdated = append(outdated, current.withdrawLocked())
		b.publishLocked(id)
	}
	b.mu.Unlock()
	for _, ended := range outdated {
		b.retire(ctx, ended)
	}
	return graphs, nil
}

// joinHeld returns the running instance of an enabled backend or the attempt
// that starts one.
func (b *Backends) joinHeld(graphs plugins.Graphs, id mcpserver.ID) (*instance, *attempt, error) {
	graph, err := graphs.Backend(id)
	if err != nil {
		return nil, nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, nil, errClosed
	}
	current := b.entryLocked(id)
	b.endWithdrawnLocked(current)
	switch {
	case current.live != nil:
		return current.live, nil, nil
	case current.connecting():
		return nil, current.attempt, nil
	default:
		return nil, b.beginLocked(b.config.Lifetime.Context(), current, graph), nil
	}
}

var errRestarted = errors.New("it was restarted during the call")

// BeginReconnect replaces the instance of a backend, whatever its state is. It
// also ends the calls that would keep the old one.
func (b *Backends) BeginReconnect(ctx context.Context, target mcpserver.Server) (mcpapp.Attempt, error) {
	b.following.Lock()
	defer b.following.Unlock()
	graphs, err := b.followHeld(ctx)
	if err != nil {
		return nil, err
	}
	graph, err := graphs.Backend(target.ID())
	if err != nil {
		return nil, err
	}
	// The new attempt fills the same slot.
	occupants := b.occupants(graph.Unit())
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil, errClosed
	}
	current := b.entryLocked(target.ID())
	current.withdrawLocked()
	started := b.beginLocked(ctx, current, graph)
	b.mu.Unlock()
	for _, id := range occupants {
		b.config.Processes.End(id, errRestarted)
	}
	return started, nil
}

// await returns the running instance of an enabled backend. It starts one when
// there is none, and waits for an attempt that is under way.
func (b *Backends) await(ctx context.Context, id mcpserver.ID) (*instance, error) {
	for {
		if live := b.running(id); live != nil {
			return live, nil
		}
		live, joined, err := b.join(ctx, id)
		if live != nil || err != nil {
			return live, err
		}
		if err := waitFor(ctx, joined.done); err != nil {
			return nil, err
		}
		if joined.err == nil {
			return joined.live, nil
		}
		if !errors.Is(joined.err, errReplaced) {
			return nil, plugin.NotRunning(joined.title(), joined.err)
		}
	}
}

// running needs no look at the plugins: Frame withdraws an instance in the
// commit that changes its release or configuration, or disables it.
func (b *Backends) running(id mcpserver.ID) *instance {
	b.mu.Lock()
	defer b.mu.Unlock()
	current := b.entries[id]
	if current == nil {
		return nil
	}
	b.endWithdrawnLocked(current)
	return current.live
}

func (b *Backends) join(ctx context.Context, id mcpserver.ID) (*instance, *attempt, error) {
	b.following.Lock()
	defer b.following.Unlock()
	graphs, err := b.followHeld(ctx)
	if err != nil {
		return nil, nil, err
	}
	return b.joinHeld(graphs, id)
}

// Shutdown stops new attempts, retires the live instances and joins the
// attempts and watchers still running.
func (b *Backends) Shutdown(ctx context.Context) error {
	b.mu.Lock()
	var ended []*instance
	if !b.closed {
		b.closed = true
		for _, current := range b.entries {
			ended = append(ended, current.withdrawLocked())
		}
		b.publishToolsLocked()
	}
	b.mu.Unlock()
	for _, live := range ended {
		b.retire(ctx, live)
	}
	done := make(chan struct{})
	go func() {
		b.attempts.Wait()
		b.watchers.Wait()
		close(done)
	}()
	return waitFor(ctx, done)
}

func (b *Backends) retire(ctx context.Context, ended *instance) {
	if ended == nil {
		return
	}
	if err := b.retireInstance(ended.ID); err != nil {
		slog.WarnContext(ctx, "backend: an ended instance could not be retired", telemetry.MCPServer(ended.server.ID().String()), telemetry.Error(err))
	}
}

func (b *Backends) retireInstance(id string) error {
	if err := b.config.Host.RetireInstance(context.Background(), id); err != nil && !errors.Is(err, framehost.ErrUnavailable) {
		return err
	}
	return nil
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

package backend

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/samber/lo"
)

var (
	errClosed       = fmt.Errorf("%w: the backends of this Runtime are closed", plugin.ErrUnavailable)
	errOtherRelease = fmt.Errorf("%w: the plugin runs another one now", plugin.ErrStale)
)

type pluginCatalog interface {
	Graphs(context.Context) (plugins.Graphs, error)
}

type Config struct {
	Host    framehost.Host
	Catalog pluginCatalog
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

// Backends owns the running instance of each installed backend, its state and
// its Tool catalog. The installed plugins and the user's choices between them
// decide which backends run and with what. Frame owns the process of an instance
// and its retirement.
type Backends struct {
	config Config

	// following is held from a reading of the plugins until every backend agrees
	// with it, so that no reading brings back what a newer one ended.
	following sync.Mutex

	scopeMu sync.Mutex
	scope   framehost.ScopeGrant

	mu      sync.Mutex
	entries map[identity.InstallationID]*entry // nil after shutdown starts
	sink    func([]Tool) bool
	work    sync.WaitGroup
}

type entry struct {
	id identity.InstallationID
	// A failed start or process leaves its graph for the next catalog change.
	// Withdrawing the backend releases the graph and everything it ran with.
	graph   *plugins.Graph
	pending *attempt
	live    *instance
	// The next start waits for cleanup even after withdrawal.
	settled <-chan struct{}
	// answers are the client reads that find their source here. An ended
	// instance keeps them: a call starts its successor.
	answers []invalidation.Resource
	// refused records that a call was turned away since a source last arrived.
	refused bool
}

func (e *entry) state() plugins.BackendState {
	switch {
	case e.pending != nil:
		return plugins.BackendStarting
	case e.live != nil:
		return plugins.BackendRunning
	case e.graph != nil:
		return plugins.BackendFailed
	default:
		return plugins.BackendIdle
	}
}

// The caller retires the withdrawn instance outside the lock.
func (e *entry) withdrawLocked() *instance {
	if e.pending != nil {
		e.pending.cancel()
	}
	live := e.live
	e.graph, e.pending, e.live = nil, nil, nil
	return live
}

func NewBackends(config Config) (*Backends, error) {
	if !config.Host.Valid() || !config.Lifetime.Valid() {
		return nil, errors.New("backend: backends require a Frame host and a lifetime")
	}
	if err := dependency.Require("backend", dependency.Set{
		"plugin catalog":      config.Catalog,
		"processes":           config.Processes,
		"grants":              config.Grants,
		"recovery boundary":   config.Ready,
		"selection resources": config.SelectionResources,
		"invalidations":       config.Publish,
	}); err != nil {
		return nil, err
	}
	return &Backends{config: config, entries: map[identity.InstallationID]*entry{}}, nil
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

// Statuses says how the backend of each enabled plugin stands.
func (b *Backends) Statuses(ctx context.Context) ([]plugins.BackendStatus, error) {
	graphs, err := b.config.Catalog.Graphs(ctx)
	if err != nil {
		return nil, err
	}
	enabled := graphs.Enabled()
	statuses := make([]plugins.BackendStatus, 0, len(enabled))
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, id := range enabled {
		status := plugins.BackendStatus{InstallationID: id, State: plugins.BackendIdle}
		if current := b.entries[id]; current != nil {
			status.State = current.state()
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}

// Pending names a backend of one of the releases that is starting or could not
// start. Its next use tries again, so work that waits need not.
func (b *Backends) Pending(releases []plugin.Dependency) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, release := range releases {
		current := b.entries[release.InstallationID]
		if current == nil {
			continue
		}
		if state := current.state(); state == plugins.BackendStarting || state == plugins.BackendFailed {
			return plugin.NotRunning(current.graph.Title(), nil)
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
	for _, id := range graphs.Eager() {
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
		if current.state() == plugins.BackendIdle {
			continue
		}
		graph, err := graphs.Backend(id)
		if err == nil && graph.Equal(current.graph) {
			continue
		}
		if err == nil && graph.Unit() == current.graph.Unit() {
			// Readers keep their endpoint when only its providers or inputs change.
			b.config.Publish.Notify(dataNotice(graph.Owner(), ""))
		}
		outdated = append(outdated, current.withdrawLocked())
	}
	if len(outdated) != 0 {
		b.publishLocked()
	}
	b.mu.Unlock()
	for _, ended := range outdated {
		b.retire(ctx, ended)
	}
	return graphs, nil
}

// joinHeld returns the running instance of an enabled backend or the attempt
// that starts one.
func (b *Backends) joinHeld(graphs plugins.Graphs, id identity.InstallationID) (*instance, *attempt, error) {
	graph, err := graphs.Backend(id)
	if err != nil {
		return nil, nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.entries == nil {
		return nil, nil, errClosed
	}
	current := b.entryLocked(id)
	b.endWithdrawnLocked(current)
	switch {
	case current.live != nil:
		return current.live, nil, nil
	case current.pending != nil:
		return nil, current.pending, nil
	default:
		return nil, b.beginLocked(current, graph), nil
	}
}

// resume restarts eager consumers when their provider returns.
func (b *Backends) resume(ctx context.Context, provider plugin.Dependency) error {
	b.following.Lock()
	defer b.following.Unlock()
	graphs, err := b.followHeld(ctx)
	if err != nil {
		return err
	}
	for _, consumer := range graphs.Eager() {
		graph, unavailable := graphs.Backend(consumer)
		if unavailable != nil || !graph.DependsOn(provider) {
			continue
		}
		_, _, started := b.joinHeld(graphs, consumer)
		err = errors.Join(err, started)
	}
	return err
}

var errRestarted = errors.New("it was restarted during the call")

// Restart replaces the instance of a backend, whatever its state is. It also
// ends the calls that would keep the old one.
func (b *Backends) Restart(ctx context.Context, id identity.InstallationID) error {
	b.following.Lock()
	defer b.following.Unlock()
	graphs, err := b.followHeld(ctx)
	if err != nil {
		return err
	}
	graph, err := graphs.Backend(id)
	if err != nil {
		return err
	}
	// The new attempt fills the same slot.
	occupants := b.occupants(graph.Unit())
	b.mu.Lock()
	if b.entries == nil {
		b.mu.Unlock()
		return errClosed
	}
	current := b.entryLocked(id)
	current.withdrawLocked()
	b.beginLocked(current, graph)
	b.mu.Unlock()
	for _, occupant := range occupants {
		b.config.Processes.End(occupant, errRestarted)
	}
	return nil
}

// await returns the running instance of an enabled backend. It starts one when
// there is none, and waits for an attempt that is under way.
func (b *Backends) await(ctx context.Context, id identity.InstallationID) (*instance, error) {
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
			return nil, plugin.NotRunning(joined.graph.Title(), joined.err)
		}
	}
}

// running needs no look at the plugins: Frame withdraws an instance in the
// commit that changes its release or configuration, or disables it.
func (b *Backends) running(id identity.InstallationID) *instance {
	b.mu.Lock()
	defer b.mu.Unlock()
	current := b.entries[id]
	// Leave withdrawal to follow: a provider change can end a live instance
	// before the catalog change reaches its readers.
	if current == nil || current.live == nil || current.live.ended() {
		return nil
	}
	return current.live
}

func (b *Backends) join(ctx context.Context, id identity.InstallationID) (*instance, *attempt, error) {
	b.following.Lock()
	defer b.following.Unlock()
	graphs, err := b.followHeld(ctx)
	if err != nil {
		return nil, nil, err
	}
	return b.joinHeld(graphs, id)
}

// BeginShutdown withdraws the catalog before Frame starts closing the Host.
// Frame owns retirement of all its instances, including unfinished starts.
func (b *Backends) BeginShutdown() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, current := range b.entries {
		current.withdrawLocked()
	}
	b.entries = nil
	b.publishToolsLocked()
}

// Wait joins the attempts and watchers after the Host has begun closing.
func (b *Backends) Wait() { b.work.Wait() }

func (b *Backends) retire(ctx context.Context, ended *instance) {
	if ended == nil {
		return
	}
	if err := b.retireInstance(ended.ID); err != nil {
		slog.WarnContext(ctx, "backend: an ended instance could not be retired", telemetry.InstallationID(ended.actor.InstallationID()), telemetry.Error(err))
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
	return slices.SortedFunc(maps.Values(b.entries), func(left, right *entry) int { return strings.Compare(left.id.String(), right.id.String()) })
}

func (b *Backends) entryLocked(id identity.InstallationID) *entry {
	current := b.entries[id]
	if current == nil {
		current = &entry{id: id}
		b.entries[id] = current
	}
	return current
}

func dataNotice(owner plugin.Dependency, contribution plugin.ContributionID) invalidation.Notice {
	return invalidation.Notice{Resource: invalidation.PluginData, Source: extension.ContributionSource{
		InstallationID: owner.InstallationID.String(), Release: owner.Digest.String(), Contribution: contribution.String(),
	}}
}

// A backend's exports can share data. A write through one export can change
// what a consumer reads through another. Invalidate the consumer's own
// endpoint without exposing its providers to the subscriber.
func (b *Backends) DataChanged(owner plugin.Dependency, contribution plugin.ContributionID) {
	notices := []invalidation.Notice{dataNotice(owner, contribution)}
	b.mu.Lock()
	for _, current := range b.entries {
		if graph := current.graph; graph != nil && graph.DependsOn(owner) {
			notices = append(notices, dataNotice(graph.Owner(), ""))
		}
	}
	b.mu.Unlock()
	b.config.Publish.Notify(notices...)
}

func (b *Backends) publishLocked() {
	b.publishToolsLocked()
	b.config.Publish.Notify(invalidation.Notice{Resource: invalidation.Backends})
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

func (b *Backends) answersOf(release plugin.Release) []invalidation.Resource {
	var resources []invalidation.Resource
	for _, contribution := range release.Declaration().Contributions {
		for _, role := range contribution.SelectionRoles() {
			resources = append(resources, b.config.SelectionResources(role)...)
		}
	}
	return lo.Uniq(resources)
}

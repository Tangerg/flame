package backend

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/frame/sdk/go/wire"
)

// Lease holds one Frame Use of a backend instance. Every call through it runs
// inside Runtime's grant for the invocation its context carries.
type Lease struct {
	*instance
	backends *Backends
	use      framehost.Use
	once     sync.Once
	err      error
}

func (l *Lease) Actor() operation.Actor         { return l.actor }
func (l *Lease) Title() string                  { return l.release.Label().Title }
func (l *Lease) Fingerprint() framevalue.Digest { return l.server.AuthorityFingerprint() }
func (l *Lease) Server() mcpserver.ID           { return l.server.ID() }
func (l *Lease) Close() error                   { l.once.Do(l.close); return l.err }
func (l *Lease) close()                         { _, l.err = l.use.Close(context.Background()) }

func (l *Lease) current(binding plugins.ContributionBinding) (plugins.ContributionBinding, error) {
	declared, found := l.release.Contribution(binding.ContributionID)
	if !found || declared.Contract != binding.Contract || declared.Server != l.server.Name {
		return plugins.ContributionBinding{}, errOtherRelease
	}
	return plugins.NewContributionBinding(l.server.ID(), l.release.Digest(), declared.ID, declared.Contract)
}

// Release closes the lease of a call that has ended. A failed cleanup cannot
// change how it ended.
func (l *Lease) Release(ctx context.Context) {
	if err := l.Close(); err != nil {
		slog.WarnContext(ctx, "backend: release the instance of a call", telemetry.MCPServer(l.server.ID().String()), telemetry.Error(err))
	}
}

var errInvocationRequired = errors.New("backend: a call into a backend requires its invocation")

// read runs call with the service of an export that answers from the backend's
// own records. A grant would hide the one that a running command of the same
// invocation still uses for its host calls.
func (l *Lease) read(ctx context.Context, export string, call func(context.Context, frame.Service) error) error {
	source, found := l.export(export)
	if !found {
		return frame.ErrContractMismatch
	}
	return l.enter(ctx, source, call)
}

// Call runs call with the named export's service. Scoped implementations
// answer the backend's host calls only inside this call.
func (l *Lease) Call(ctx context.Context, export string, call func(context.Context, frame.Service) error, scoped ...frame.Implementation) error {
	source, found := l.export(export)
	if !found {
		return frame.ErrContractMismatch
	}
	release, err := l.backends.config.Grants.open(ctx, l.root, l.actor.WithExport(source.Export, source.Contract.Name, source.Contract.Digest), scoped)
	if err != nil {
		return err
	}
	defer release()
	return l.enter(ctx, source, call)
}

// enter runs call while the backend runs. A call that the end of the backend
// cut off fails with that end, because its caller canceled nothing.
func (l *Lease) enter(ctx context.Context, source frame.ExportRef, call func(context.Context, frame.Service) error) error {
	ended := frame.ErrClosed
	err := framehost.BorrowExport(ctx, l.use, source, func(held context.Context, service frame.Service) error {
		defer func() { ended = context.Cause(held) }()
		return call(held, service)
	})
	if ended == nil || ctx.Err() != nil || !errors.Is(err, ended) {
		return err
	}
	stopped := plugin.NotRunning(l.Title(), ended)
	if errors.Is(err, frame.ErrOutcomeUnknown) {
		return fmt.Errorf("%w: %w", frame.ErrOutcomeUnknown, stopped)
	}
	return stopped
}

// Query runs call like Call, for a query of the export.
func (l *Lease) Query(ctx context.Context, export string, call func(context.Context, frame.Service) error, scoped ...frame.Implementation) error {
	return queryError(ctx, export, l.Call(ctx, export, call, scoped...))
}

// queryError corrects how a call of name that changes nothing failed. Frame
// claims an unknown outcome for every call it cannot answer, but such a call has
// none to lose.
func queryError(ctx context.Context, name string, err error) error {
	if !errors.Is(err, frame.ErrOutcomeUnknown) {
		return err
	}
	if ended := frame.ContextError(ctx); ended != nil {
		return ended
	}
	if stopped, known := errors.AsType[*plugin.UnavailableError](err); known {
		return stopped
	}
	return &queryFailure{name: name, cause: err}
}

// queryFailure hides what its cause matches, such as an unknown outcome or a
// cancellation inside the plugin.
type queryFailure struct {
	name  string
	cause error
}

func (f *queryFailure) Error() string {
	if _, answered := errors.AsType[*wire.Problem](f.cause); answered {
		return f.name + " could not answer; plugins.log has the reason"
	}
	return f.name + " could not answer: " + f.cause.Error()
}

func (l *Lease) export(name string) (frame.ExportRef, bool) {
	sources := l.use.Sources()
	index := slices.IndexFunc(sources, func(source frame.ExportRef) bool {
		return source.UnitRef == l.root && source.Export == name
	})
	if index < 0 {
		return frame.ExportRef{}, false
	}
	return sources[index], true
}

// Borrow leases the running instance of an enabled backend, and starts one when
// there is none.
func (b *Backends) Borrow(ctx context.Context, id mcpserver.ID) (*Lease, error) {
	live, err := b.await(ctx, id)
	if err != nil {
		return nil, err
	}
	lease, err := b.borrow(ctx, live)
	if err == nil || !live.ended() {
		return lease, err
	}
	// Its successor gets one try. A process that does not stay up must not start
	// again and again.
	if live, err = b.await(ctx, id); err != nil {
		return nil, err
	}
	return b.borrow(ctx, live)
}

// BorrowContribution leases the backend that serves a contribution now, and
// names the contribution as its release declares it. The caller can have found
// it in an earlier one.
func (b *Backends) BorrowContribution(ctx context.Context, binding plugins.ContributionBinding) (plugins.ContributionBinding, *Lease, error) {
	lease, err := b.Borrow(ctx, binding.ServerID())
	if err != nil {
		return binding, nil, err
	}
	current, err := lease.current(binding)
	if err != nil {
		return binding, nil, errors.Join(err, lease.Close())
	}
	return current, lease, nil
}

// BorrowRelease is Borrow for work that was given this release of the backend.
func (b *Backends) BorrowRelease(ctx context.Context, id mcpserver.ID, release framevalue.Digest) (*Lease, error) {
	lease, err := b.Borrow(ctx, id)
	if err != nil {
		return nil, err
	}
	if lease.root.Release != release {
		return nil, errors.Join(errOtherRelease, lease.Close())
	}
	return lease, nil
}

func (b *Backends) borrow(ctx context.Context, live *instance) (*Lease, error) {
	scope, err := b.openedScope(ctx)
	if err != nil {
		return nil, err
	}
	use, err := b.config.Host.Acquire(ctx, live.plan, framehost.UseConfig{Owner: b.config.Lifetime, Scope: scope})
	if err == nil {
		return &Lease{instance: live, backends: b, use: use}, nil
	}
	if err = plugins.FrameworkError(err); live.ended() || errors.Is(err, plugin.ErrUnavailable) {
		err = plugin.NotRunning(live.release.Label().Title, err)
	}
	return nil, err
}

// openedScope owns every Use. Frame opens it only after recovery.
func (b *Backends) openedScope(ctx context.Context) (framehost.ScopeGrant, error) {
	b.scopeMu.Lock()
	defer b.scopeMu.Unlock()
	if !b.scope.Valid() {
		scope, err := b.config.Host.Admission().OpenScope(ctx, "flame.backend.catalog")
		if err != nil {
			return framehost.ScopeGrant{}, err
		}
		b.scope = scope
	}
	return b.scope, nil
}

// Invoke calls a contribution once, for a query or for a command whose backend
// retains no reply. Command serves one that does.
func Invoke[P, R any](ctx context.Context, lease *Lease, contribution plugin.ContributionID, method frame.TypedMethod[P, R], input P, scoped ...frame.Implementation) (R, error) {
	var value R
	if method.Method().Kind() == frame.Query {
		err := lease.Query(ctx, contribution.String(), func(ctx context.Context, service frame.Service) error {
			var err error
			value, err = method.Query(ctx, service, input)
			return err
		}, scoped...)
		return value, err
	}
	err := lease.Call(ctx, contribution.String(), func(ctx context.Context, service frame.Service) error {
		invocation, found := framecall.InvocationFrom(ctx)
		if !found {
			return errInvocationRequired
		}
		var err error
		value, err = method.Command(ctx, service, invocation.ID, input)
		return err
	}, scoped...)
	return value, err
}

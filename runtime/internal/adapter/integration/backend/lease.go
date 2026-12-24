package backend

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	sdkbackend "github.com/Tangerg/flame/sdk/go/plugin/backend"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/frame/sdk/go/wire"
)

// Lease holds one Frame Use of a backend instance. Every call through it runs
// inside Runtime's grant for the invocation its context carries.
type Lease struct {
	backends    *Backends
	id          mcpserver.ID
	use         framehost.Use
	root        frame.UnitRef
	process     framehost.InstanceRef
	release     plugin.Release
	activation  plugin.Activation
	actor       operation.Actor
	fingerprint framevalue.Digest
	once        sync.Once
	err         error
}

func (l *Lease) Activation() plugin.Activation  { return l.activation }
func (l *Lease) Actor() operation.Actor         { return l.actor }
func (l *Lease) Fingerprint() framevalue.Digest { return l.fingerprint }
func (l *Lease) Server() mcpserver.ID           { return l.id }
func (l *Lease) Context() context.Context       { return l.use.Context() }
func (l *Lease) Close() error                   { l.once.Do(l.close); return l.err }
func (l *Lease) close()                         { _, l.err = l.use.Close(context.Background()) }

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
	return framehost.BorrowExport(ctx, l.use, source, call)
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
	return &queryFailure{name: name, cause: err}
}

type queryFailure struct {
	name  string
	cause error
}

func (f *queryFailure) Error() string {
	if _, answered := errors.AsType[*wire.Problem](f.cause); answered {
		return f.name + " could not answer; the log of its plugin has the reason"
	}
	return f.name + " could not answer: " + f.cause.Error()
}

func (f *queryFailure) Is(target error) bool {
	return target != frame.ErrOutcomeUnknown && errors.Is(f.cause, target)
}

func (f *queryFailure) As(target any) bool { return errors.As(f.cause, target) }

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

// Borrow leases the backend's live instance, connecting a successor when its
// previous instance ended.
func (b *Backends) Borrow(ctx context.Context, id mcpserver.ID) (*Lease, error) {
	live, err := b.await(ctx, id)
	if err != nil {
		return nil, unavailable(id, err)
	}
	return b.borrowInstance(ctx, id, live)
}

// borrowInstance leases the listed instance and never a successor.
func (b *Backends) borrowInstance(ctx context.Context, id mcpserver.ID, listed *instance) (*Lease, error) {
	lease, err := b.borrowPlan(ctx, id, listed.plan)
	if err != nil {
		return nil, unavailable(id, err)
	}
	if lease.process.ID != listed.ID {
		return nil, unavailable(id, errors.Join(ErrUnavailable, lease.Close()))
	}
	return lease, nil
}

// Activation is the binding of the backend's live instance. Re-reading current
// selections would retarget waiting work after a collaborator changed its own.
func (b *Backends) Activation(ctx context.Context, id mcpserver.ID) (plugin.Activation, error) {
	live, err := b.await(ctx, id)
	if err != nil {
		return plugin.Activation{}, unavailable(id, err)
	}
	return live.activation, nil
}

// BorrowActivation leases the instance of an original binding.
func (b *Backends) BorrowActivation(ctx context.Context, id mcpserver.ID, activation plugin.Activation) (*Lease, error) {
	if err := activation.Validate(); err != nil {
		return nil, err
	}
	b.mu.Lock()
	closed := b.closed
	var live *instance
	if current := b.entries[id]; current != nil && current.live != nil && current.live.activation.Equal(activation) {
		live = current.live
	}
	b.mu.Unlock()
	if closed {
		return nil, unavailable(id, ErrUnavailable)
	}
	if live != nil {
		lease, err := b.borrowPlan(ctx, id, live.plan)
		return lease, unavailable(id, err)
	}
	use, err := b.acquireOriginal(ctx, activation)
	if err != nil {
		return nil, unavailable(id, plugins.FrameworkError(err))
	}
	lease, err := b.open(ctx, id, use)
	return lease, unavailable(id, err)
}

func (b *Backends) await(ctx context.Context, id mcpserver.ID) (*instance, error) {
	server, found, err := b.config.Servers.Definition(ctx, id)
	if err != nil {
		return nil, err
	}
	if !found || !server.Enabled {
		return nil, ErrUnavailable
	}
	for {
		b.mu.Lock()
		current := b.entries[id]
		if current != nil && current.live != nil && current.live.server.SameConnection(server) {
			live := current.live
			b.mu.Unlock()
			return live, nil
		}
		pending, _, err := b.beginLocked(b.config.Lifetime.Context(), server, forUse)
		b.mu.Unlock()
		if err != nil {
			return nil, err
		}
		if pending == nil {
			return nil, ErrUnavailable
		}
		pending.startExecution()
		select {
		case <-ctx.Done():
			return nil, frame.ContextError(ctx)
		case <-pending.done:
			if pending.err != nil {
				return nil, errors.Join(ErrUnavailable, pending.err)
			}
		}
	}
}

func (b *Backends) borrowPlan(ctx context.Context, id mcpserver.ID, plan framehost.BindingPlan) (*Lease, error) {
	config, err := b.useConfig(ctx)
	if err != nil {
		return nil, err
	}
	use, err := b.config.Host.Acquire(ctx, plan, config)
	if err != nil {
		return nil, plugins.FrameworkError(err)
	}
	return b.open(ctx, id, use)
}

// acquireOriginal borrows the graph its owner accepted. A stale answer ends one
// attempt and leaves the record as it was: an instance withdrew while the graph
// prepared. One successor may take its place. A graph that loses another
// instance has a process that does not stay up.
func (b *Backends) acquireOriginal(ctx context.Context, original plugin.Activation) (framehost.Use, error) {
	use, err := b.acquireRecord(ctx, original)
	if errors.Is(err, framehost.ErrStaleBinding) {
		return b.acquireRecord(ctx, original)
	}
	return use, err
}

func (b *Backends) acquireRecord(ctx context.Context, original plugin.Activation) (framehost.Use, error) {
	if err := b.awaitRetired(ctx, original.Binding()); err != nil {
		return framehost.Use{}, err
	}
	config, err := b.useConfig(ctx)
	if err != nil {
		return framehost.Use{}, err
	}
	return b.config.Host.AcquireRecord(ctx, "", original.Identity().String(), config)
}

func (b *Backends) useConfig(ctx context.Context) (framehost.UseConfig, error) {
	grant, err := b.config.Permission.grant(ctx)
	return framehost.UseConfig{Owner: b.config.Lifetime, Scope: grant}, err
}

// open leases an admitted Use, or releases it.
func (b *Backends) open(ctx context.Context, id mcpserver.ID, use framehost.Use) (_ *Lease, err error) {
	defer func() {
		if err != nil {
			_, closeErr := use.Close(context.WithoutCancel(ctx))
			err = plugins.FrameworkError(errors.Join(err, closeErr))
		}
	}()
	installation, found := id.Origin().Installation()
	if !found {
		return nil, plugin.ErrInvalid
	}
	unit := plugins.BackendUnit(id.Name())
	sources := use.Sources()
	index := slices.IndexFunc(sources, func(source frame.ExportRef) bool {
		return source.InstallationID == installation.Host() && source.UnitID == unit
	})
	if index < 0 {
		return nil, framehost.ErrStaleBinding
	}
	root := sources[index].UnitRef
	instance, err := use.RootInstance(ctx, root)
	if err != nil {
		return nil, err
	}
	activation, err := plugin.NewActivation(use.Binding())
	if err != nil {
		return nil, err
	}
	snapshot, found, err := b.config.Installations.Get(ctx, installation)
	if err != nil {
		return nil, err
	}
	if !found || snapshot.Selected.Digest() != root.Release {
		return nil, plugin.ErrStale
	}
	actor, server, err := backendActor(b.config.Packages, snapshot, id.Name())
	if err != nil {
		return nil, err
	}
	return &Lease{backends: b, id: id, use: use, root: root, process: instance, release: snapshot.Selected, activation: activation, actor: actor, fingerprint: server.AuthorityFingerprint()}, nil
}

func unavailable(id mcpserver.ID, err error) error {
	if _, installed := id.Origin().Installation(); installed && errors.Is(err, ErrUnavailable) && !errors.Is(err, plugin.ErrUnavailable) {
		return errors.Join(plugin.ErrUnavailable, err)
	}
	return err
}

// Receipt reads the retained reply of a command whose answer was lost. A
// retained refusal is returned as the command's settled error.
func (l *Lease) Receipt(ctx context.Context, method frame.Method, input framevalue.JSON) (_ framevalue.JSON, found bool, _ error) {
	invocation, found := framecall.InvocationFrom(ctx)
	if !found || method.Kind() != frame.Command {
		return framevalue.JSON{}, false, frame.ErrInvalid
	}
	read, err := pluginsdk.ReceiptMethod()
	if err != nil {
		return framevalue.JSON{}, false, err
	}
	request := pluginsdk.ReceiptRequest{ID: pluginsdk.CommandID(invocation.ID), Method: method.Name(), InputDigest: input.Digest()}
	if err := request.Validate(); err != nil {
		return framevalue.JSON{}, false, err
	}
	var receipt pluginsdk.Receipt
	err = l.Query(ctx, sdkbackend.ReceiptsExport, func(ctx context.Context, receipts frame.Service) error {
		var err error
		receipt, err = read.Query(ctx, receipts, request)
		return err
	})
	return decodeReceipt(method, receipt, err)
}

func (b *Backends) RetainedReceipt(ctx context.Context, snapshot plugin.Snapshot, record plugin.CommandBinding, method frame.Method) (framevalue.JSON, bool, error) {
	receipt, err := b.config.Packages.RetainedReceipt(ctx, snapshot, record)
	return decodeReceipt(method, receipt, err)
}

func decodeReceipt(method frame.Method, receipt pluginsdk.Receipt, err error) (framevalue.JSON, bool, error) {
	if err != nil || !receipt.HasReply() {
		return framevalue.JSON{}, false, err
	}
	reply, err := pluginsdk.DecodeReply[framevalue.JSON](receipt.Reply)
	if err != nil {
		return framevalue.JSON{}, true, err
	}
	if err := method.ValidateOutput(reply); err != nil {
		return framevalue.JSON{}, true, errors.Join(frame.ErrContractMismatch, err)
	}
	return reply, true, nil
}

// Invoke uses the captured invocation for both the grant and the contribution's
// command identity. Model Tools have a separate, namespaced receipt protocol.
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
			return frame.ErrInvalid
		}
		var err error
		value, err = method.Command(ctx, service, invocation.ID, input)
		return err
	}, scoped...)
	return value, err
}

// ReadReceipt reads the retained reply of a command whose outcome was lost.
func ReadReceipt[P, R any](ctx context.Context, lease *Lease, method frame.TypedMethod[P, R], input P) (R, bool, error) {
	var value R
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		return value, false, err
	}
	reply, found, err := lease.Receipt(ctx, method.Method(), admitted)
	if err != nil || !found {
		return value, found, err
	}
	err = reply.Decode(&value)
	return value, true, err
}

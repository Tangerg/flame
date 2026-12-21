package pluginservices

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

type CommandCalls struct {
	framework     framehost.Host
	publish       invalidation.Publish
	installations plugins.Store
	selections    plugins.SelectionStore
	compositions  plugins.CompositionStore
	backends      *backend.Backends
	routing       *plugins.Commands
}

func NewCommandCalls(host framehost.Host, store plugins.Store, selections plugins.SelectionStore, compositions plugins.CompositionStore, backends *backend.Backends, routing *plugins.Commands, publish invalidation.Publish) (*CommandCalls, error) {
	if !host.Valid() || lo.IsNil(store) || lo.IsNil(selections) || lo.IsNil(compositions) || backends == nil || routing == nil || publish == nil {
		return nil, errors.New("managed plugin: command routing, installation store and backends are required")
	}
	return &CommandCalls{framework: host, publish: publish, installations: store, selections: selections, compositions: compositions, backends: backends, routing: routing}, nil
}

type commandReply[T any] struct {
	value   T
	binding plugins.ContributionBinding
}

func (c *CommandCalls) original(ctx context.Context, record plugin.CommandBinding) (plugins.ContributionBinding, error) {
	snapshot, found, err := c.installations.Get(ctx, record.Provider.InstallationID)
	if err != nil {
		return plugins.ContributionBinding{}, err
	}
	if !found || snapshot.Selected.Digest() != record.Provider.Digest || !snapshot.Installation.ServerEnabled(record.Server) {
		return plugins.ContributionBinding{}, plugin.ErrUnavailable
	}
	contribution, found := snapshot.Selected.Contribution(record.Contribution)
	if !found || contribution.Server != record.Server || contribution.Contract != record.Contract {
		return plugins.ContributionBinding{}, plugin.ErrUnavailable
	}
	return plugins.BindContribution(snapshot, contribution)
}

func invokeResolvedCommand[P, R any](ctx context.Context, c *CommandCalls, method string, input P, validate func(R) error, resolve func(context.Context) (plugins.ContributionBinding, error), scoped ...frame.Implementation) (commandReply[R], error) {
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		return commandReply[R]{}, err
	}
	var value R
	route := commandRoute{method: method, input: admitted, resolve: resolve, target: func(installation identity.InstallationID) framecall.Target {
		return framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.String()}
	}}
	reply, err := invokeRawCommand(ctx, c, route, func(result framevalue.JSON) error {
		if err := result.Decode(&value); err != nil {
			return err
		}
		if validate != nil {
			return validate(value)
		}
		return nil
	}, scoped...)
	if err != nil {
		var zero R
		value = zero
	}
	return commandReply[R]{value: value, binding: reply.binding}, err
}

func invokeRawCommand(ctx context.Context, c *CommandCalls, route commandRoute, validate func(framevalue.JSON) error, scoped ...frame.Implementation) (_ commandReply[framevalue.JSON], returned error) {
	var zero commandReply[framevalue.JSON]
	ctx, command, err := c.openCommand(ctx, route)
	if err != nil {
		return zero, err
	}
	defer func() { returned = errors.Join(returned, command.close()) }()
	dispatch, err := command.admit(ctx)
	if err != nil {
		return zero, err
	}
	result, err := command.run(ctx, dispatch, nil, validate, scoped)
	if err != nil {
		return zero, err
	}
	return commandReply[framevalue.JSON]{value: result, binding: command.binding}, nil
}

func (c *CommandCalls) beginCommand(ctx context.Context, route commandRoute) (plugins.OpenedCall, error) {
	ctx, command, err := c.openCommand(ctx, route)
	if err != nil {
		return plugins.OpenedCall{}, err
	}
	dispatch, err := command.admit(ctx)
	if err != nil {
		return plugins.OpenedCall{}, errors.Join(err, command.close())
	}
	invoke := leasedInvocation(ctx, command.close, func(send frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
		return command.run(ctx, dispatch, send, framevalue.JSON.Validate, nil)
	})
	return plugins.OpenedCall{Invoke: invoke, Dispatched: dispatch}, nil
}

func (o *openedCommand) admit(ctx context.Context) (bool, error) {
	if o.record.Phase != plugin.CommandPrepared {
		return false, nil
	}
	return true, o.dispatch(ctx)
}

func (o *openedCommand) run(ctx context.Context, dispatch bool, send frame.Send[framevalue.JSON], validate func(framevalue.JSON) error, scoped []frame.Implementation) (framevalue.JSON, error) {
	var result framevalue.JSON
	var err error
	if dispatch {
		result, err = o.invoke(ctx, send, scoped)
		o.calls.publish.Notify(invalidation.Notice{Resource: invalidation.PluginData, Source: o.binding.ContributionSource()})
	} else {
		result, err = o.readReceipt(ctx)
	}
	return o.settle(ctx, result, err, validate)
}

type openedCommand struct {
	calls   *CommandCalls
	record  plugin.CommandBinding
	method  frame.Method
	binding plugins.ContributionBinding
	lease   *backend.Lease
}

func (c *CommandCalls) openCommand(ctx context.Context, route commandRoute) (context.Context, *openedCommand, error) {
	record, err := c.admitCommandRoute(ctx, route)
	if err != nil {
		return ctx, nil, err
	}
	return c.openCaptured(ctx, record, route)
}

func (c *CommandCalls) openCaptured(ctx context.Context, record plugin.CommandBinding, route commandRoute) (context.Context, *openedCommand, error) {
	ctx, err := framecall.WithInvocation(ctx, record.Invocation)
	if err != nil {
		return ctx, nil, err
	}
	command := &openedCommand{calls: c, record: record}
	fail := func(err error) (context.Context, *openedCommand, error) {
		if command.record.Phase.WasDispatched() {
			err = errors.Join(plugin.ErrCommandUnconfirmed, err)
		}
		return ctx, nil, errors.Join(err, command.close())
	}
	if command.method, err = route.commandMethod(record.Contract); err != nil {
		return fail(err)
	}
	binding, err := c.original(ctx, record)
	if err != nil {
		return fail(err)
	}
	lease, err := c.backends.BorrowActivation(ctx, binding.ServerID(), record.Activation)
	if err != nil {
		return fail(err)
	}
	binding.Activation = record.Activation
	command.binding, command.lease = binding, lease
	return ctx, command, nil
}

func (o *openedCommand) invoke(ctx context.Context, send frame.Send[framevalue.JSON], scoped []frame.Implementation) (framevalue.JSON, error) {
	invocation, err := frame.NewCommandInvocation(o.record.ID, o.record.Method, o.record.Input)
	if err != nil {
		return framevalue.JSON{}, err
	}
	return invokeExport(ctx, o.lease, o.record.Contribution.String(), invocation, send, scoped...)
}

func (o *openedCommand) dispatch(ctx context.Context) error {
	record, err := o.calls.routing.Dispatch(ctx, o.record.ID, o.calls.admitDispatch)
	if err != nil {
		return err
	}
	o.record = record
	return nil
}

func (o *openedCommand) readReceipt(ctx context.Context) (framevalue.JSON, error) {
	result, found, err := o.lease.Receipt(ctx, o.method, o.record.Input)
	if err == nil && !found {
		err = plugin.ErrCommandUnconfirmed
	}
	return result, err
}

func (o *openedCommand) settle(ctx context.Context, result framevalue.JSON, err error, validate func(framevalue.JSON) error) (framevalue.JSON, error) {
	if _, refused := frame.RefusalOf(err); err != nil && !refused {
		return framevalue.JSON{}, errors.Join(plugin.ErrCommandUnconfirmed, err)
	}
	if err == nil {
		if invalid := validate(result); invalid != nil {
			return framevalue.JSON{}, errors.Join(plugin.ErrCommandUnconfirmed, invalid)
		}
	}
	outcome := plugin.CommandSucceeded
	if err != nil {
		outcome = plugin.CommandRefused
	}
	if observeErr := o.calls.routing.Observe(ctx, o.record.ID, outcome); observeErr != nil {
		return framevalue.JSON{}, errors.Join(plugin.ErrCommandUnconfirmed, err, observeErr)
	}
	return result, err
}

func (o *openedCommand) close() error {
	var err error
	if o.lease != nil {
		err = o.lease.Close()
	}
	if err != nil && o.record.Phase.WasDispatched() {
		return errors.Join(plugin.ErrCommandUnconfirmed, err)
	}
	return err
}

func (c *CommandCalls) admitDispatch(ctx context.Context, record plugin.CommandBinding) error {
	if _, err := c.original(ctx, record); err != nil {
		return err
	}
	return c.framework.ValidateBindingUnder(ctx, record.Activation.Binding())
}

func (c *CommandCalls) Invalidate(ctx context.Context, source plugin.ContributionSource, commit operation.Reply[struct{}]) error {
	actor, found := operation.ActorFrom(ctx)
	if !found || actor.InstallationID() != source.Installation || actor.Release() != source.Release {
		return plugins.ErrAudienceForbidden
	}
	err := commit(ctx, func(tx context.Context) (struct{}, error) {
		var empty struct{}
		snapshot, found, err := c.installations.Get(tx, actor.InstallationID())
		if err != nil {
			return empty, err
		}
		if !found {
			return empty, plugin.ErrStale
		}
		if err := actor.CheckInstallation(snapshot); err != nil {
			return empty, err
		}
		owner, _, err := source.Match(snapshot.Selected)
		if err != nil {
			return empty, err
		}
		if owner.Server != actor.Server() {
			return empty, plugins.ErrAudienceForbidden
		}
		return empty, nil
	})
	if err != nil {
		return err
	}
	c.publish.Notify(invalidation.Notice{Resource: invalidation.PluginData, Source: extension.ContributionSource{InstallationID: source.Installation.String(), Release: source.Release.String(), Contribution: source.Contribution.String()}})
	return nil
}

// A command route names the method and admitted input, how a new route picks its
// contribution, which invocation target it captures, and what an existing route
// must still satisfy.
type commandRoute struct {
	method    string
	input     framevalue.JSON
	streaming bool
	resolve   func(context.Context) (plugins.ContributionBinding, error)
	target    func(identity.InstallationID) framecall.Target
	accepts   func(plugin.CommandBinding) error
}

func (r commandRoute) commandMethod(contract framevalue.JSON) (frame.Method, error) {
	required, err := plugincontract.ParseCapability(contract.Bytes())
	if err != nil {
		return frame.Method{}, err
	}
	method, found := required.Method(r.method)
	if !found || method.Kind() != frame.Command || method.Streaming() != r.streaming {
		return frame.Method{}, plugin.ErrInvalid
	}
	return method, nil
}

func (c *CommandCalls) admitCommandRoute(ctx context.Context, route commandRoute) (plugin.CommandBinding, error) {
	id := operation.Identity(ctx)
	capture := func(installation identity.InstallationID) (framecall.Invocation, error) {
		return operation.Capture(ctx, route.target(installation))
	}
	command, found, err := c.routing.Find(ctx, id, route.method, route.input)
	if err == nil && !found {
		command, err = c.bindCommandRoute(ctx, id, route, capture)
	}
	if errors.Is(err, plugin.ErrCommandConflict) {
		return plugin.CommandBinding{}, fmt.Errorf("managed plugin: %w", errors.Join(frame.ErrConflict, err))
	}
	if err != nil {
		return plugin.CommandBinding{}, err
	}
	record := command.Snapshot()
	invocation, err := capture(record.Provider.InstallationID)
	if err != nil {
		return plugin.CommandBinding{}, err
	}
	if invocation != record.Invocation {
		return plugin.CommandBinding{}, errors.Join(frame.ErrConflict, plugin.ErrCommandConflict)
	}
	if route.accepts != nil {
		if err := route.accepts(record); err != nil {
			return plugin.CommandBinding{}, err
		}
	}
	return record, nil
}

func (c *CommandCalls) bindCommandRoute(ctx context.Context, id string, route commandRoute, capture func(identity.InstallationID) (framecall.Invocation, error)) (_ *plugin.Command, returned error) {
	candidate, err := route.resolve(ctx)
	if err != nil {
		return nil, err
	}
	method, err := route.commandMethod(candidate.Contract)
	if err != nil {
		return nil, err
	}
	if err := method.ValidateInput(route.input); err != nil {
		return nil, errors.Join(plugin.ErrInvalid, err)
	}
	lease, err := borrowContribution(ctx, c.backends, candidate)
	if err != nil {
		return nil, err
	}
	defer func() { returned = errors.Join(returned, lease.Close()) }()
	activation := lease.Activation()
	return c.routing.Bind(ctx, id, route.method, route.input, func(ctx context.Context) (plugins.CommandAdmission, error) {
		current, err := route.resolve(ctx)
		if err != nil {
			return plugins.CommandAdmission{}, err
		}
		if !current.SameContribution(candidate) {
			return plugins.CommandAdmission{}, plugin.ErrUnavailable
		}
		if _, err := c.original(ctx, plugin.CommandBinding{Provider: candidate.Dependency(), Server: candidate.ServerID().Name(), Contribution: candidate.ContributionID, Contract: candidate.Contract}); err != nil {
			return plugins.CommandAdmission{}, err
		}
		if err := c.framework.ValidateBindingUnder(ctx, activation.Binding()); err != nil {
			return plugins.CommandAdmission{}, plugins.FrameworkError(err)
		}
		return plugins.CommandAdmission{Binding: current, Activation: activation}, nil
	}, capture)
}

// Receipt never obtains dispatch authority. Only the original invocation
// and activation can prove a result, even if a newer release is selected.
func (c *CommandCalls) Receipt(ctx context.Context, command *plugin.Command, streaming bool) (_ framevalue.JSON, returned error) {
	if err := admitCaller(ctx); err != nil {
		return framevalue.JSON{}, err
	}
	record := command.Snapshot()
	if !record.Phase.WasDispatched() {
		return framevalue.JSON{}, plugin.ErrCommandUnconfirmed
	}
	ctx, opened, err := c.openCaptured(ctx, record, commandRoute{method: record.Method, streaming: streaming})
	if err != nil {
		return framevalue.JSON{}, err
	}
	defer func() { returned = errors.Join(returned, opened.lease.Close()) }()
	result, err := opened.readReceipt(ctx)
	if record.Phase.Settled() {
		if _, refusal := frame.RefusalOf(err); (err == nil || refusal) && (refusal != (record.Phase == plugin.CommandRefused)) {
			return framevalue.JSON{}, plugin.ErrCommandConflict
		}
		return result, err
	}
	return opened.settle(ctx, result, err, framevalue.JSON.Validate)
}

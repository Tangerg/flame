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
	hostOperations *plugins.HostOperations
	framework      framehost.Host
	publish        invalidation.Publish
	installations  plugins.Store
	selections     plugins.SelectionStore
	compositions   plugins.CompositionStore
	backends       *backend.Backends
	routing        *plugins.Commands
}

type CommandCallsConfig struct {
	Host           framehost.Host
	HostOperations *plugins.HostOperations
	Installations  plugins.Store
	Selections     plugins.SelectionStore
	Compositions   plugins.CompositionStore
	Backends       *backend.Backends
	Routing        *plugins.Commands
	Publish        invalidation.Publish
}

func NewCommandCalls(cfg CommandCallsConfig) (*CommandCalls, error) {
	if !cfg.Host.Valid() || cfg.HostOperations == nil || lo.IsNil(cfg.Installations) || lo.IsNil(cfg.Selections) || lo.IsNil(cfg.Compositions) || cfg.Backends == nil || cfg.Routing == nil || cfg.Publish == nil {
		return nil, errors.New("managed plugin: host operations, command routing, installation store and backends are required")
	}
	return &CommandCalls{
		framework: cfg.Host, hostOperations: cfg.HostOperations, publish: cfg.Publish,
		installations: cfg.Installations, selections: cfg.Selections, compositions: cfg.Compositions,
		backends: cfg.Backends, routing: cfg.Routing,
	}, nil
}

type commandReply[T any] struct {
	value   T
	binding plugins.ContributionBinding
}

// Only the release and process graph that admitted a command may finish it. A
// settled reply belongs to the installation, whose current release reads it.
func (c *CommandCalls) captured(ctx context.Context, record plugin.CommandBinding) (plugin.Snapshot, plugins.ContributionBinding, error) {
	snapshot, found, err := c.installations.Get(ctx, record.Provider.InstallationID)
	if err != nil {
		return plugin.Snapshot{}, plugins.ContributionBinding{}, err
	}
	settled := record.Phase.Settled()
	if !found || !settled && snapshot.Selected.Digest() != record.Provider.Digest {
		return plugin.Snapshot{}, plugins.ContributionBinding{}, plugin.ErrUnavailable
	}
	contribution, found := snapshot.Selected.Contribution(record.Contribution)
	if !found || contribution.Server != record.Server || contribution.Contract != record.Contract {
		return plugin.Snapshot{}, plugins.ContributionBinding{}, plugin.ErrUnavailable
	}
	binding, err := plugins.BindContribution(snapshot, contribution)
	if !settled {
		binding.Activation = record.Activation
	}
	return snapshot, binding, err
}

func (c *CommandCalls) original(ctx context.Context, record plugin.CommandBinding) (plugins.ContributionBinding, error) {
	snapshot, binding, err := c.captured(ctx, record)
	if err != nil {
		return plugins.ContributionBinding{}, err
	}
	if !snapshot.Installation.ServerEnabled(record.Server) {
		return plugins.ContributionBinding{}, plugin.ErrUnavailable
	}
	return binding, nil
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
	receipt, err := o.settle(ctx, result, err, validate)
	if err != nil {
		return framevalue.JSON{}, err
	}
	return receipt.Reply.Output, receipt.Reply.Refusal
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
	ctx, err = framecall.WithInvocation(ctx, record.Invocation)
	if err != nil {
		return ctx, nil, err
	}
	opened := &openedCommand{calls: c, record: record}
	if opened.method, err = route.commandMethod(record.Contract); err == nil {
		opened.binding, err = c.original(ctx, record)
	}
	if err == nil {
		opened.lease, err = borrowContribution(ctx, c.backends, opened.binding)
	}
	if err != nil {
		return ctx, nil, opened.failure(err)
	}
	return ctx, opened, nil
}

// Losing access to a result cannot reopen an observed decision.
func (o *openedCommand) failure(err error) error {
	if err != nil && o.record.Phase == plugin.CommandDispatched {
		return errors.Join(plugin.ErrCommandUnconfirmed, err)
	}
	return err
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
	if !found {
		// A refusal of the read itself is not a refusal of the command.
		err = errors.Join(plugin.ErrReceiptUnavailable, err)
	}
	return result, err
}

func (o *openedCommand) settle(ctx context.Context, result framevalue.JSON, err error, validate func(framevalue.JSON) error) (plugins.CommandReceipt, error) {
	var empty plugins.CommandReceipt
	if _, refused := frame.RefusalOf(err); err != nil && !refused {
		return empty, o.failure(err)
	}
	outcome := plugin.CommandRefused
	if err == nil {
		if invalid := validate(result); invalid != nil {
			return empty, o.failure(invalid)
		}
		outcome = plugin.CommandSucceeded
	}
	if o.record.Phase.Settled() {
		if o.record.Phase != outcome {
			return empty, plugin.ErrCommandConflict
		}
	} else {
		observed, observeErr := o.calls.routing.Observe(ctx, o.record.ID, outcome)
		if observeErr != nil {
			return empty, o.failure(errors.Join(err, observeErr))
		}
		o.record = observed
	}
	return plugins.CommandReceipt{Phase: o.record.Phase, Reply: &plugins.CommandReply{Output: result, Refusal: err}}, nil
}

func (o *openedCommand) close() error {
	var err error
	if o.lease != nil {
		err = o.lease.Close()
	}
	return o.failure(err)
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

// Receipt never obtains dispatch authority.
func (c *CommandCalls) Receipt(ctx context.Context, command *plugin.Command, streaming bool) (_ plugins.CommandReceipt, returned error) {
	var empty plugins.CommandReceipt
	if err := admitCaller(ctx); err != nil {
		return empty, err
	}
	record := command.Snapshot()
	if !record.Phase.WasDispatched() {
		return empty, plugin.ErrCommandUnconfirmed
	}
	snapshot, binding, err := c.captured(ctx, record)
	if err != nil {
		return empty, err
	}
	route := commandRoute{method: record.Method, streaming: streaming}
	method, err := route.commandMethod(record.Contract)
	if err != nil {
		return empty, err
	}
	opened := &openedCommand{calls: c, record: record, method: method, binding: binding}
	if !snapshot.Installation.ServerEnabled(record.Server) {
		if record.Phase.Settled() {
			return plugins.CommandReceipt{Phase: record.Phase}, nil
		}
		result, found, err := c.backends.RetainedReceipt(ctx, snapshot, record, method)
		if !found {
			return empty, errors.Join(plugin.ErrCommandUnconfirmed, err)
		}
		receipt, err := opened.settle(ctx, result, err, framevalue.JSON.Validate)
		receipt.Reply = nil
		return receipt, err
	}
	ctx, err = framecall.WithInvocation(ctx, record.Invocation)
	if err != nil {
		return empty, err
	}
	opened.lease, err = borrowContribution(ctx, c.backends, binding)
	if err != nil {
		return empty, opened.failure(err)
	}
	defer func() { returned = errors.Join(returned, opened.close()) }()
	result, err := opened.readReceipt(ctx)
	return opened.settle(ctx, result, err, framevalue.JSON.Validate)
}

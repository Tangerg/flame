package pluginservices

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/samber/lo"
)

// runningCommands knows which commands this process is still sending.
type runningCommands interface {
	TrackDispatch(id string) (finished func())
	ActiveDispatch(id string) <-chan struct{}
}

// CommandCalls sends commands to installed contributions and learns how each of
// them ended. Runtime's record proves that a command was sent, and the plugin
// owns its end.
type CommandCalls struct {
	hostOperations *plugins.HostOperations
	framework      framehost.Host
	publish        invalidation.Publish
	installations  plugins.Store
	selections     plugins.SelectionStore
	compositions   plugins.CompositionStore
	backends       *backend.Backends
	routing        *plugins.Commands
	running        runningCommands
}

type CommandCallsConfig struct {
	Host           framehost.Host
	HostOperations *plugins.HostOperations
	Installations  plugins.Store
	Selections     plugins.SelectionStore
	Compositions   plugins.CompositionStore
	Backends       *backend.Backends
	Routing        *plugins.Commands
	Running        runningCommands
	Publish        invalidation.Publish
}

func NewCommandCalls(cfg CommandCallsConfig) (*CommandCalls, error) {
	if !cfg.Host.Valid() || cfg.HostOperations == nil || lo.IsNil(cfg.Installations) || lo.IsNil(cfg.Selections) || lo.IsNil(cfg.Compositions) || cfg.Backends == nil || cfg.Routing == nil || lo.IsNil(cfg.Running) || cfg.Publish == nil {
		return nil, errors.New("managed plugin: host operations, command routing, installation store and backends are required")
	}
	return &CommandCalls{
		framework: cfg.Host, hostOperations: cfg.HostOperations, publish: cfg.Publish,
		installations: cfg.Installations, selections: cfg.Selections, compositions: cfg.Compositions,
		backends: cfg.Backends, routing: cfg.Routing, running: cfg.Running,
	}, nil
}

// A command route names the method and admitted input, how a new command picks
// its contribution, and which invocation target it captures.
type commandRoute struct {
	method    string
	input     framevalue.JSON
	streaming bool
	resolve   func(context.Context) (plugins.ContributionBinding, error)
	target    func(identity.InstallationID) framecall.Target
}

func (r commandRoute) commandMethod(contract *plugincontract.Capability) (frame.Method, error) {
	method, found := contract.Method(r.method)
	if !found || method.Kind() != frame.Command || method.Streaming() != r.streaming {
		return frame.Method{}, plugin.ErrInvalid
	}
	return method, nil
}

// openedCommand is a recorded command. Only the call that recorded it holds the
// lease to send it.
type openedCommand struct {
	calls    *CommandCalls
	record   plugin.CommandRecord
	method   frame.Method
	lease    *backend.Lease
	finished func()
}

func (c *CommandCalls) openCommand(ctx context.Context, route commandRoute) (*openedCommand, error) {
	id := operation.Identity(ctx)
	record, found, err := c.routing.Find(ctx, id, route.method, route.input)
	opened := &openedCommand{calls: c, record: record}
	if err == nil && !found {
		opened, err = c.acceptCommand(ctx, id, route)
	}
	if err == nil && opened.lease == nil {
		err = route.admitReplay(ctx, opened.record)
	}
	if errors.Is(err, plugin.ErrCommandConflict) {
		return nil, fmt.Errorf("managed plugin: %w", errors.Join(frame.ErrConflict, err))
	}
	if err != nil {
		return nil, err
	}
	return opened, nil
}

func (r commandRoute) admitReplay(ctx context.Context, record plugin.CommandRecord) error {
	invocation, err := operation.Capture(ctx, r.target(record.Source.Installation))
	if err != nil {
		return err
	}
	if invocation != record.Invocation {
		return plugin.ErrCommandConflict
	}
	return nil
}

// acceptCommand records a command together with the instance that will receive
// it. Another call may have recorded the same command first.
func (c *CommandCalls) acceptCommand(ctx context.Context, id string, route commandRoute) (*openedCommand, error) {
	candidate, err := route.resolve(ctx)
	if err != nil {
		return nil, err
	}
	contract, err := plugincontract.ParseCapability(candidate.Contract.Bytes())
	if err != nil {
		return nil, err
	}
	method, err := route.commandMethod(contract)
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
	opened := &openedCommand{calls: c, method: method, lease: lease}
	var accepted bool
	opened.record, accepted, err = c.routing.Accept(ctx, id, route.method, route.input, func(ctx context.Context) (*plugin.Command, error) {
		if err := c.admitSource(ctx, route, candidate, lease.Activation()); err != nil {
			return nil, err
		}
		invocation, err := operation.Capture(ctx, route.target(candidate.InstallationID()))
		if err != nil {
			return nil, err
		}
		command, err := plugin.NewCommand(contract, plugin.CommandRecord{
			ID: id, Method: route.method, Input: route.input, Source: candidate.Source(contract), Server: candidate.ServerID().Name(), Invocation: invocation,
		})
		if err != nil {
			return nil, err
		}
		// Whoever reads the record must also learn that it is still being sent.
		opened.finished = c.running.TrackDispatch(id)
		return command, nil
	})
	if err != nil || !accepted {
		opened.release(ctx)
		return &openedCommand{calls: c, record: opened.record}, err
	}
	return opened, nil
}

func (c *CommandCalls) admitSource(ctx context.Context, route commandRoute, candidate plugins.ContributionBinding, activation plugin.Activation) error {
	current, err := route.resolve(ctx)
	if err != nil {
		return err
	}
	if !current.SameContribution(candidate) || !activation.DependsOn(candidate.Dependency()) {
		return plugin.ErrUnavailable
	}
	return plugins.FrameworkError(c.framework.ValidateBindingUnder(ctx, activation.Binding()))
}

func (o *openedCommand) release(ctx context.Context) {
	if o.lease != nil {
		o.lease.Release(ctx)
	}
	if o.finished != nil {
		o.finished()
	}
}

// run sends the command, or learns the end of one that was sent before.
func (o *openedCommand) run(ctx context.Context, emit frame.Send[framevalue.JSON], scoped []frame.Implementation) (plugins.CommandReceipt, error) {
	if o.lease == nil {
		return o.calls.observe(ctx, o.record)
	}
	defer o.release(ctx)
	ctx, err := framecall.WithInvocation(ctx, o.record.Invocation)
	if err != nil {
		return plugins.CommandReceipt{}, err
	}
	end, err := o.lease.Command(ctx, o.record.Source.Contribution, o.method, o.record.Input, emit, scoped...)
	o.calls.publish.Notify(invalidation.Notice{Resource: invalidation.PluginData, Source: o.record.Source.Member()})
	if err != nil {
		return plugins.CommandReceipt{}, err
	}
	return o.calls.settle(ctx, o.record, end)
}

// settle records the phase that the plugin stated. An end cannot change, so
// evidence that contradicts a recorded phase is no evidence.
func (c *CommandCalls) settle(ctx context.Context, record plugin.CommandRecord, end plugins.CommandEnd) (plugins.CommandReceipt, error) {
	phase := end.Phase()
	switch {
	case record.Phase.Settled() && phase != record.Phase:
		return plugins.CommandReceipt{Phase: record.Phase}, plugin.ErrReceiptUnavailable
	case phase != record.Phase:
		if err := c.routing.Observe(context.WithoutCancel(ctx), record.ID, phase); err != nil {
			return plugins.CommandReceipt{}, errors.Join(plugin.ErrCommandUnconfirmed, err)
		}
	}
	return plugins.CommandReceipt{Phase: phase, End: &end}, nil
}

var errPluginRemoved = &pluginsdk.Unconfirmed{Message: "the plugin was removed before its answer arrived"}

// observe learns from the plugin's current release how a command ended, and
// never sends it. ErrReceiptUnavailable leaves the phase Runtime recorded.
func (c *CommandCalls) observe(ctx context.Context, record plugin.CommandRecord) (plugins.CommandReceipt, error) {
	record, err := c.awaitSent(ctx, record)
	if err != nil {
		return plugins.CommandReceipt{}, err
	}
	snapshot, server, found, err := c.owner(ctx, record)
	if err != nil {
		return plugins.CommandReceipt{}, err
	}
	if !found && record.Phase.Settled() {
		return plugins.CommandReceipt{Phase: record.Phase}, plugin.ErrReceiptUnavailable
	}
	if !found {
		return plugins.CommandReceipt{Phase: record.Phase, End: &plugins.CommandEnd{Failure: errPluginRemoved}}, nil
	}
	end, err := c.readEnd(ctx, server, record)
	if err != nil {
		unreadable := plugin.ErrCommandUnconfirmed
		if record.Phase.Settled() {
			unreadable = plugin.ErrReceiptUnavailable
		}
		return plugins.CommandReceipt{Phase: record.Phase}, errors.Join(unreadable, err)
	}
	method, found, err := currentMethod(snapshot, record)
	if err != nil {
		return plugins.CommandReceipt{}, err
	}
	if found {
		end = end.Under(method)
	}
	receipt, err := c.settle(ctx, record, end)
	if err == nil && !found {
		receipt.End, err = nil, plugin.ErrReceiptUnavailable
	}
	return receipt, err
}

// awaitSent waits while this process sends the command. A record is visible
// before its command is sent, and a backend denies one it has not received.
func (c *CommandCalls) awaitSent(ctx context.Context, record plugin.CommandRecord) (plugin.CommandRecord, error) {
	sending := c.running.ActiveDispatch(record.ID)
	if sending == nil {
		return record, nil
	}
	select {
	case <-ctx.Done():
		return record, frame.ContextError(ctx)
	case <-sending:
	}
	current, _, err := c.routing.Find(ctx, record.ID, record.Method, record.Input)
	return current, err
}

// owner finds the backend that still holds the command's receipt.
func (c *CommandCalls) owner(ctx context.Context, record plugin.CommandRecord) (plugin.Snapshot, mcpserver.ID, bool, error) {
	snapshot, found, err := c.installations.Get(ctx, record.Source.Installation)
	if err != nil || !found {
		return plugin.Snapshot{}, mcpserver.ID{}, false, err
	}
	declared, err := snapshot.Selected.InstallationServerIDs(record.Source.Installation)
	if err != nil {
		return plugin.Snapshot{}, mcpserver.ID{}, false, err
	}
	index := slices.IndexFunc(declared, func(id mcpserver.ID) bool { return id.Name() == record.Server })
	if index < 0 {
		return plugin.Snapshot{}, mcpserver.ID{}, false, nil
	}
	return snapshot, declared[index], true, nil
}

func (c *CommandCalls) readEnd(ctx context.Context, server mcpserver.ID, record plugin.CommandRecord) (plugins.CommandEnd, error) {
	ctx, err := framecall.WithInvocation(ctx, record.Invocation)
	if err != nil {
		return plugins.CommandEnd{}, err
	}
	lease, err := c.backends.Borrow(ctx, server)
	if err != nil {
		return plugins.CommandEnd{}, err
	}
	defer lease.Release(ctx)
	return lease.End(ctx, record.Method, record.Input)
}

// currentMethod finds the method a command was sent under while the current
// release still declares the same contract.
func currentMethod(snapshot plugin.Snapshot, record plugin.CommandRecord) (frame.Method, bool, error) {
	declared, found := snapshot.Selected.Contribution(record.Source.Contribution)
	if !found || declared.Contract.Digest() != record.Source.ContractDigest {
		return frame.Method{}, false, nil
	}
	contract, err := plugincontract.ParseCapability(declared.Contract.Bytes())
	if err != nil {
		return frame.Method{}, false, err
	}
	method, found := contract.Method(record.Method)
	return method, found, nil
}

// settleCommand runs one command of Runtime's own to its end.
func (c *CommandCalls) settleCommand(ctx context.Context, route commandRoute, scoped ...frame.Implementation) (plugin.CommandRecord, plugins.CommandReceipt, error) {
	opened, err := c.openCommand(ctx, route)
	if err != nil {
		return plugin.CommandRecord{}, plugins.CommandReceipt{}, err
	}
	receipt, err := opened.run(ctx, nil, scoped)
	return opened.record, receipt, err
}

// invokeCommand settles a command for its output. A failure the plugin settled
// on is an error like an end that nobody can learn.
func (c *CommandCalls) invokeCommand(ctx context.Context, route commandRoute, scoped ...frame.Implementation) (plugin.CommandRecord, framevalue.JSON, error) {
	record, receipt, err := c.settleCommand(ctx, route, scoped...)
	if err != nil {
		return record, framevalue.JSON{}, err
	}
	output, err := receipt.End.Result()
	return record, output, err
}

func installationTarget(installation identity.InstallationID) framecall.Target {
	return framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.String()}
}

// installationCommand routes a command to the installation that resolve picks.
func installationCommand(method string, input any, resolve func(context.Context) (plugins.ContributionBinding, error)) (commandRoute, error) {
	admitted, err := framevalue.EncodeJSON(input)
	return commandRoute{method: method, input: admitted, resolve: resolve, target: installationTarget}, err
}

func invokeResolvedCommand[P, R any](ctx context.Context, c *CommandCalls, method frame.TypedMethod[P, R], input P, resolve func(context.Context) (plugins.ContributionBinding, error), scoped ...frame.Implementation) (R, error) {
	var value R
	route, err := installationCommand(method.Method().Name(), input, resolve)
	if err != nil {
		return value, err
	}
	_, output, err := c.invokeCommand(ctx, route, scoped...)
	if err != nil {
		return value, err
	}
	err = output.Decode(&value)
	return value, err
}

func boundTo(binding plugins.ContributionBinding) func(context.Context) (plugins.ContributionBinding, error) {
	return func(context.Context) (plugins.ContributionBinding, error) { return binding, nil }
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
	c.publish.Notify(invalidation.Notice{Resource: invalidation.PluginData, Source: source.Member()})
	return nil
}

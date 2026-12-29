package pluginservices

import (
	"context"
	"errors"
	"fmt"

	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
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
	backends       *backendadapter.Backends
	routing        *plugins.Commands
	running        runningCommands
}

type CommandCallsConfig struct {
	Host           framehost.Host
	HostOperations *plugins.HostOperations
	Installations  plugins.Store
	Selections     plugins.SelectionStore
	Compositions   plugins.CompositionStore
	Backends       *backendadapter.Backends
	Routing        *plugins.Commands
	Running        runningCommands
	Publish        invalidation.Publish
}

func NewCommandCalls(cfg CommandCallsConfig) (*CommandCalls, error) {
	if !cfg.Host.Valid() {
		return nil, errors.New("managed plugin: command calls require a Frame host")
	}
	if err := dependency.Require("managed plugin: command calls", dependency.Set{
		"host operations":    cfg.HostOperations,
		"installation store": cfg.Installations,
		"selection store":    cfg.Selections,
		"composition store":  cfg.Compositions,
		"backends":           cfg.Backends,
		"command routing":    cfg.Routing,
		"running commands":   cfg.Running,
		"invalidations":      cfg.Publish,
	}); err != nil {
		return nil, err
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
	// prepare checks a new command before borrowing a backend or starting a transaction.
	prepare func(context.Context) error
	resolve func(context.Context) (plugin.ContributionSource, error)
	target  func(identity.InstallationID) framecall.Target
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
	input    framevalue.JSON
	lease    *backendadapter.Lease
	finished func()
}

func (c *CommandCalls) openCommand(ctx context.Context, route commandRoute) (*openedCommand, error) {
	record, found, err := c.routing.Find(ctx, operation.Identity(ctx), route.method, route.input.Digest())
	opened := &openedCommand{calls: c, record: record}
	if err == nil && !found {
		opened, err = c.acceptCommand(ctx, route)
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
func (c *CommandCalls) acceptCommand(ctx context.Context, route commandRoute) (*openedCommand, error) {
	if route.prepare != nil {
		if err := route.prepare(ctx); err != nil {
			return nil, err
		}
	}
	candidate, err := route.resolve(ctx)
	if err != nil {
		return nil, err
	}
	snapshot, _, err := c.installations.Get(ctx, candidate.Installation)
	if err != nil {
		return nil, err
	}
	declared, err := candidate.Active(snapshot)
	if err != nil {
		return nil, err
	}
	method, err := route.commandMethod(declared.Contract)
	if err != nil {
		return nil, err
	}
	invocation, err := operation.Capture(ctx, route.target(candidate.Installation))
	if err != nil {
		return nil, err
	}
	command, err := plugin.NewCommand(candidate, method, invocation, route.input)
	if err != nil {
		return nil, err
	}
	lease, err := borrowContribution(ctx, c.backends, candidate)
	if err != nil {
		return nil, err
	}
	opened := &openedCommand{calls: c, method: method, input: route.input, lease: lease}
	var accepted bool
	opened.record, accepted, err = c.routing.Accept(ctx, command, func(ctx context.Context) error {
		if err := c.admitSource(ctx, route, candidate); err != nil {
			return err
		}
		// Whoever reads the record must also learn that it is still being sent.
		opened.finished = c.running.TrackDispatch(invocation.ID)
		return nil
	})
	if err != nil || !accepted {
		opened.release(ctx)
		return &openedCommand{calls: c, record: opened.record}, err
	}
	return opened, nil
}

func (c *CommandCalls) admitSource(ctx context.Context, route commandRoute, candidate plugin.ContributionSource) error {
	current, err := route.resolve(ctx)
	if err != nil {
		return err
	}
	if current != candidate {
		return plugin.ErrUnavailable
	}
	return plugins.RequireReleasesUnder(ctx, c.framework, []plugin.Dependency{candidate.Dependency()})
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
func (o *openedCommand) run(ctx context.Context, emit frame.Send[framevalue.JSON]) (plugins.CommandReceipt, error) {
	if o.lease == nil {
		return o.calls.observe(ctx, o.record)
	}
	defer o.release(ctx)
	ctx, err := framecall.WithInvocation(ctx, o.record.Invocation)
	if err != nil {
		return plugins.CommandReceipt{}, err
	}
	end, err := o.lease.Command(ctx, o.record.Source.Contribution, o.method, o.input, emit)
	o.calls.publish.Notify(dataNotices(o.record.Source)...)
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
		if err := c.routing.Observe(context.WithoutCancel(ctx), record.ID(), phase); err != nil {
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
	snapshot, found, err := c.owner(ctx, record)
	if err != nil {
		return plugins.CommandReceipt{}, err
	}
	if !found && record.Phase.Settled() {
		return plugins.CommandReceipt{Phase: record.Phase}, plugin.ErrReceiptUnavailable
	}
	if !found {
		return plugins.CommandReceipt{Phase: record.Phase, End: &plugins.CommandEnd{Failure: errPluginRemoved}}, nil
	}
	end, err := c.readEnd(ctx, record)
	if err != nil {
		unreadable := plugin.ErrCommandUnconfirmed
		if record.Phase.Settled() {
			unreadable = plugin.ErrReceiptUnavailable
		}
		return plugins.CommandReceipt{Phase: record.Phase}, errors.Join(unreadable, err)
	}
	method, found := currentMethod(snapshot, record)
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
	sending := c.running.ActiveDispatch(record.ID())
	if sending == nil {
		return record, nil
	}
	select {
	case <-ctx.Done():
		return record, frame.ContextError(ctx)
	case <-sending:
	}
	current, _, err := c.routing.Find(ctx, record.ID(), record.Method, record.InputDigest)
	return current, err
}

// owner finds the plugin whose backend holds the command's receipt.
func (c *CommandCalls) owner(ctx context.Context, record plugin.CommandRecord) (plugin.Snapshot, bool, error) {
	snapshot, found, err := c.installations.Get(ctx, record.Source.Installation)
	if err != nil || !found {
		return plugin.Snapshot{}, false, err
	}
	_, answers := snapshot.Selected.Backend()
	return snapshot, answers, nil
}

func (c *CommandCalls) readEnd(ctx context.Context, record plugin.CommandRecord) (plugins.CommandEnd, error) {
	ctx, err := framecall.WithInvocation(ctx, record.Invocation)
	if err != nil {
		return plugins.CommandEnd{}, err
	}
	lease, err := c.backends.Borrow(ctx, record.Source.Installation)
	if err != nil {
		return plugins.CommandEnd{}, err
	}
	defer lease.Release(ctx)
	return lease.End(ctx, record.Method, record.InputDigest)
}

// currentMethod finds the method a command was sent under while the current
// release still declares the same contract.
func currentMethod(snapshot plugin.Snapshot, record plugin.CommandRecord) (frame.Method, bool) {
	declared, found := snapshot.Selected.Contribution(record.Source.Contribution)
	if !found || declared.Contract.Identity().Digest() != record.Source.ContractDigest {
		return frame.Method{}, false
	}
	return declared.Contract.Method(record.Method)
}

// settleCommand runs one command of Runtime's own to its end.
func (c *CommandCalls) settleCommand(ctx context.Context, route commandRoute) (plugin.CommandRecord, plugins.CommandReceipt, error) {
	opened, err := c.openCommand(ctx, route)
	if err != nil {
		return plugin.CommandRecord{}, plugins.CommandReceipt{}, err
	}
	receipt, err := opened.run(ctx, nil)
	return opened.record, receipt, err
}

// invokeCommand settles a command for its output. A failure the plugin settled
// on is an error like an end that nobody can learn.
func (c *CommandCalls) invokeCommand(ctx context.Context, route commandRoute) (plugin.CommandRecord, framevalue.JSON, error) {
	record, receipt, err := c.settleCommand(ctx, route)
	if err != nil {
		return record, framevalue.JSON{}, err
	}
	output, err := receipt.End.Result()
	return record, output, err
}

// installationCommand routes a command to the installation that resolve picks.
func installationCommand(method string, input any, resolve func(context.Context) (plugin.ContributionSource, error)) (commandRoute, error) {
	admitted, err := framevalue.EncodeJSON(input)
	return commandRoute{method: method, input: admitted, resolve: resolve, target: plugin.InstallationTarget}, err
}

func invokeBoundCommand[P, R any](ctx context.Context, c *CommandCalls, method frame.TypedMethod[P, R], input P, source plugin.ContributionSource) (R, error) {
	var value R
	route, err := installationCommand(method.Method().Name(), input, func(context.Context) (plugin.ContributionSource, error) { return source, nil })
	if err != nil {
		return value, err
	}
	_, output, err := c.invokeCommand(ctx, route)
	if err != nil {
		return value, err
	}
	err = output.Decode(&value)
	return value, err
}

func (c *CommandCalls) Invalidate(ctx context.Context, source plugin.ContributionSource, commit operation.Reply[struct{}]) error {
	actor, found := operation.ActorFrom(ctx)
	if !found || actor.InstallationID() != source.Installation || actor.Release() != source.Release {
		return plugins.ErrAudienceForbidden
	}
	err := commit(ctx, func(ctx context.Context) (struct{}, error) {
		var empty struct{}
		snapshot, found, err := c.installations.Get(ctx, actor.InstallationID())
		if err != nil {
			return empty, err
		}
		if !found {
			return empty, plugin.ErrStale
		}
		if err := actor.CheckInstallation(snapshot); err != nil {
			return empty, err
		}
		_, err = source.Match(snapshot.Selected)
		return empty, err
	})
	if err != nil {
		return err
	}
	c.publish.Notify(dataNotices(source)...)
	return nil
}

package pluginservices

import (
	"context"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"

	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

var (
	errStreamUnconfirmed  = errors.New("managed plugin: stream ended without a confirmed result")
	errInvocationRequired = errors.New("managed plugin: the caller's invocation is required")
)

// role finds who serves a role now.
func (c *CommandCalls) role(ctx context.Context, contract *plugincontract.Capability) (plugins.RoleResolution, error) {
	return plugins.ResolveRole(ctx, c.framework, c.installations, c.selections, contract, contract.Config().Reference)
}

// required finds the provider for work that cannot go on without the role.
func (c *CommandCalls) required(ctx context.Context, contract *plugincontract.Capability) (plugin.ContributionSource, error) {
	resolved, err := c.role(ctx, contract)
	if err != nil {
		return plugin.ContributionSource{}, err
	}
	return resolved.Required()
}

func (c *CommandCalls) requiredSession(ctx context.Context, contract *plugincontract.Capability) (plugin.ContributionSource, *backendadapter.Lease, error) {
	resolved, err := c.role(ctx, contract)
	if err != nil {
		return plugin.ContributionSource{}, nil, err
	}
	return c.open(ctx, resolved)
}

func (c *CommandCalls) open(ctx context.Context, resolved plugins.RoleResolution) (plugin.ContributionSource, *backendadapter.Lease, error) {
	source, err := resolved.Required()
	if err != nil {
		return source, nil, err
	}
	return c.backends.BorrowContribution(ctx, source)
}

// author is the choice that a new document records of its provider.
func (c *CommandCalls) author(ctx context.Context, contract *plugincontract.Capability) (plugin.BindingChoice, error) {
	source, err := c.required(ctx, contract)
	if err != nil {
		return plugin.BindingChoice{}, err
	}
	return source.Choice(), nil
}

func (c *CommandCalls) hasAuthor(ctx context.Context, contract *plugincontract.Capability) (bool, error) {
	resolved, err := c.role(ctx, contract)
	return resolved.Availability == plugin.Available, err
}

// authorSession reaches the provider that issued an existing document or
// decision, through whichever release its installation runs now.
func (c *CommandCalls) authorSession(ctx context.Context, contract *plugincontract.Capability, author plugin.BindingChoice) (plugin.ContributionSource, *backendadapter.Lease, error) {
	resolved, err := plugins.ResolveChoice(ctx, c.framework, c.installations, contract, author)
	if err != nil {
		return plugin.ContributionSource{}, nil, err
	}
	return c.open(ctx, resolved)
}

// reach fails while the backend of a contribution cannot run, and starts it
// when it is idle.
func reach(ctx context.Context, backends *backendadapter.Backends, source plugin.ContributionSource) error {
	lease, err := borrowContribution(ctx, backends, source)
	if err != nil {
		return err
	}
	return lease.Close()
}

// query calls a contribution's query under an invocation targeting its
// installation.
func query[P, R any](ctx context.Context, source plugin.ContributionSource, lease *backendadapter.Lease, method frame.TypedMethod[P, R], input P, scoped ...frame.Implementation) (R, error) {
	var zero R
	ctx, err := queryContext(ctx, source)
	if err != nil {
		return zero, err
	}
	return backendadapter.Invoke(ctx, lease, source.Contribution, method, input, scoped...)
}

func queryContext(ctx context.Context, source plugin.ContributionSource) (context.Context, error) {
	if operation.Identity(ctx) == "" {
		ctx = operation.Bind(ctx, "plugins.query", "")
	}
	invocation, err := operation.Capture(ctx, plugin.InstallationTarget(source.Installation))
	if err != nil {
		return nil, err
	}
	return framecall.WithInvocation(ctx, invocation)
}

// callContribution runs one query phase of a call-scoped contribution under
// the caller's invocation.
func callContribution[P, R any](ctx context.Context, backends *backendadapter.Backends, source plugin.ContributionSource, method frame.TypedMethod[P, R], input P) (_ R, returned error) {
	var zero R
	calling, err := enterContributionPhase(ctx, source)
	if err != nil {
		return zero, err
	}
	if _, found := framecall.InvocationFrom(calling); !found {
		return zero, errInvocationRequired
	}
	lease, err := borrowContribution(calling, backends, source)
	if err != nil {
		return zero, err
	}
	defer func() { returned = errors.Join(returned, lease.Close()) }()
	return backendadapter.Invoke(calling, lease, source.Contribution, method, input)
}

// borrowContribution leases a backend for work that keeps the release it was
// given.
func borrowContribution(ctx context.Context, backends *backendadapter.Backends, source plugin.ContributionSource) (*backendadapter.Lease, error) {
	return backends.BorrowRelease(ctx, source.Dependency())
}

package pluginservices

import (
	"context"
	"errors"
	"fmt"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framehost "github.com/Tangerg/frame/runtime/host"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

var (
	errInactive           = errors.New("managed plugin: no enabled owner")
	errUseClosed          = errors.New("managed plugin: call use has closed")
	errStreamUnconfirmed  = errors.New("managed plugin: stream ended without a confirmed result")
	errInvocationRequired = errors.New("managed plugin: the caller's invocation is required")
)

func contributionSession(ctx context.Context, host framehost.Host, store plugins.Store, selections plugins.SelectionStore, backends *backend.Backends, required *plugincontract.Capability) (plugins.ContributionBinding, *backend.Lease, error) {
	binding, found, err := plugins.SelectedContribution(ctx, host, store, selections, required)
	if err != nil {
		return binding, nil, err
	}
	if !found {
		return binding, nil, fmt.Errorf("%w: %w: %s", plugin.ErrUnavailable, errInactive, required.Config().Reference)
	}
	return awaitContributionSession(ctx, backends, binding)
}

func (c *CommandCalls) selectedAuthor(ctx context.Context, contract *plugincontract.Capability) (plugin.BindingChoice, bool, error) {
	binding, found, err := plugins.SelectedContribution(ctx, c.framework, c.installations, c.selections, contract)
	if err != nil || !found {
		return plugin.BindingChoice{}, false, err
	}
	return binding.Choice(), true, nil
}

// authorSession reaches the provider that issued an existing document or
// decision, through whichever release its installation runs now.
func (c *CommandCalls) authorSession(ctx context.Context, contract *plugincontract.Capability, author plugin.BindingChoice) (plugins.ContributionBinding, *backend.Lease, error) {
	resolved, err := plugins.ResolveChoice(ctx, c.framework, c.installations, contract, author)
	if err != nil {
		return plugins.ContributionBinding{}, nil, err
	}
	if resolved.Availability != plugin.Available {
		return plugins.ContributionBinding{}, nil, fmt.Errorf("%w: %s contribution %s of installation %s is %s", plugin.ErrUnavailable, contract.Config().Reference, author.Contribution, author.Installation, resolved.Availability)
	}
	return awaitContributionSession(ctx, c.backends, resolved.Binding)
}

func awaitContributionSession(ctx context.Context, backends *backend.Backends, binding plugins.ContributionBinding) (plugins.ContributionBinding, *backend.Lease, error) {
	activation, err := backends.Activation(ctx, binding.ServerID())
	if err != nil {
		return binding, nil, err
	}
	original, err := plugins.OriginalActivation([]plugin.Activation{activation}, binding.ServerID(), binding.Digest)
	if err != nil {
		return binding, nil, errors.Join(plugin.ErrUnavailable, err)
	}
	binding.Activation = original
	lease, err := borrowContribution(ctx, backends, binding)
	if err != nil {
		return binding, nil, err
	}
	return binding, lease, nil
}

// query calls a contribution's query under an invocation targeting its
// installation.
func query[P, R any](ctx context.Context, location plugins.ContributionBinding, lease *backend.Lease, method frame.TypedMethod[P, R], input P, scoped ...frame.Implementation) (R, error) {
	var zero R
	ctx, err := queryContext(ctx, location)
	if err != nil {
		return zero, err
	}
	return backend.Invoke(ctx, lease, location.ContributionID, method, input, scoped...)
}

func queryContext(ctx context.Context, location plugins.ContributionBinding) (context.Context, error) {
	if operation.Identity(ctx) == "" {
		ctx = operation.Bind(ctx, "plugins.query", "")
	}
	invocation, err := operation.Capture(ctx, framecall.Target{Scope: extension.ScopeInstallation, Reference: location.InstallationID().String()})
	if err != nil {
		return nil, err
	}
	return framecall.WithInvocation(ctx, invocation)
}

// callContribution runs one query phase of a call-scoped contribution under
// the caller's invocation.
func callContribution[P, R any](ctx context.Context, backends *backend.Backends, binding plugins.ContributionBinding, method frame.TypedMethod[P, R], input P) (_ R, returned error) {
	var zero R
	calling, err := enterContributionPhase(ctx, binding)
	if err != nil {
		return zero, err
	}
	if _, found := framecall.InvocationFrom(calling); !found {
		return zero, errInvocationRequired
	}
	lease, err := borrowContribution(calling, backends, binding)
	if err != nil {
		return zero, err
	}
	defer func() { returned = errors.Join(returned, lease.Close()) }()
	return backend.Invoke(calling, lease, binding.ContributionID, method, input)
}

func borrowContribution(ctx context.Context, backends *backend.Backends, binding plugins.ContributionBinding) (*backend.Lease, error) {
	if binding.Activation.Valid() {
		return backends.BorrowActivation(ctx, binding.ServerID(), binding.Activation)
	}
	return backends.Borrow(ctx, binding.ServerID())
}

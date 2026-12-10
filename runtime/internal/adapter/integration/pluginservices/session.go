package pluginservices

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	framehost "github.com/Tangerg/frame/sdk/go/host"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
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

func workflowSession(ctx context.Context, c *CommandCalls, contract *plugincontract.Capability, source extension.ContributionSource) (plugins.ContributionBinding, *backend.Lease, error) {
	var binding plugins.ContributionBinding
	var found bool
	var err error
	if source == (extension.ContributionSource{}) {
		binding, found, err = plugins.SelectedContribution(ctx, c.framework, c.installations, c.selections, contract)
	} else {
		binding, found, err = plugins.CapturedContribution(ctx, c.framework, c.installations, contract, source)
		if err == nil && !found {
			return binding, nil, fmt.Errorf("%w: original %s contributor %s from installation %s at release %s", plugin.ErrUnavailable, contract.Config().Reference, source.Contribution, source.InstallationID, source.Release)
		}
	}
	if err != nil {
		return binding, nil, err
	}
	if !found {
		return binding, nil, plugin.ErrUnavailable
	}
	return awaitContributionSession(ctx, c.backends, binding)
}

func awaitContributionSession(ctx context.Context, backends *backend.Backends, binding plugins.ContributionBinding) (plugins.ContributionBinding, *backend.Lease, error) {
	activation, err := backends.Activation(ctx, binding.ServerID)
	if err != nil {
		return binding, nil, err
	}
	original, err := plugins.OriginalActivation([]plugin.Activation{activation}, binding.InstallationID, binding.Digest, binding.ServerName)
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
func query[P, R any](ctx context.Context, location plugins.ContributionBinding, lease *backend.Lease, name string, input P, scoped ...frame.Implementation) (R, error) {
	var zero R
	ctx, err := queryContext(ctx, location)
	if err != nil {
		return zero, err
	}
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		return zero, err
	}
	invocation, err := frame.NewQueryInvocation(name, admitted)
	if err != nil {
		return zero, err
	}
	var output framevalue.JSON
	err = lease.Call(ctx, location.ContributionID.String(), func(ctx context.Context, service frame.Service) error {
		var err error
		output, err = service.Invoke(ctx, invocation)
		return err
	}, scoped...)
	if err != nil {
		return zero, err
	}
	var value R
	if err := json.Unmarshal(output.Bytes(), &value, json.RejectUnknownMembers(true), framevalue.Numbers()); err != nil {
		return zero, err
	}
	return value, nil
}

func queryContext(ctx context.Context, location plugins.ContributionBinding) (context.Context, error) {
	if operation.Identity(ctx) == "" {
		ctx = operation.Bind(ctx, "plugins.query", "")
	}
	invocation, err := operation.Capture(ctx, framecall.Target{Scope: extension.ScopeInstallation, Reference: location.InstallationID.String()})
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
	var value R
	err = lease.Call(calling, binding.ContributionID.String(), func(ctx context.Context, service frame.Service) error {
		var err error
		value, err = method.Query(ctx, service, input)
		return err
	})
	return value, err
}

func borrowContribution(ctx context.Context, backends *backend.Backends, binding plugins.ContributionBinding) (*backend.Lease, error) {
	if binding.Activation.Valid() {
		return backends.BorrowActivation(ctx, binding.ServerID, binding.Activation)
	}
	return backends.Borrow(ctx, binding.ServerID)
}

// readReceipt reads the retained reply of a command whose outcome was lost.
func readReceipt[P, R any](ctx context.Context, lease *backend.Lease, method frame.TypedMethod[P, R], id string, input P) (R, bool, error) {
	var value R
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		return value, false, err
	}
	reply, found, err := lease.Receipt(ctx, method.Method().Name(), id, admitted)
	if err != nil || !found {
		return value, found, err
	}
	if err := method.Method().ValidateOutput(reply.Bytes()); err != nil {
		return value, true, errors.Join(frame.ErrContractMismatch, err)
	}
	return value, true, framevalue.DecodeValue(reply.Bytes(), &value, method.Method().Name())
}

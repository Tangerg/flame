package pluginservices

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/hookprovider"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"

	frame "github.com/Tangerg/frame/sdk/go"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type installedCall struct {
	calls   *CommandCalls
	request plugins.CallRequest
	method  frame.Method
}

func (c *CommandCalls) Command(ctx context.Context, id string) (*plugin.Command, error) {
	return c.routing.Get(ctx, id)
}

func (c *CommandCalls) RetireCommand(ctx context.Context, id string) error {
	return c.routing.Retire(ctx, id)
}

func (c *CommandCalls) Prepare(ctx context.Context, request plugins.CallRequest, delivery plugins.Delivery) (plugins.Call, error) {
	if err := admitCaller(ctx); err != nil {
		return nil, err
	}
	method, err := admitCallRequest(request, delivery)
	if err != nil {
		return nil, err
	}
	return &installedCall{calls: c, request: request, method: method}, nil
}

// Runtime mediates no calls between backends: a backend reaches its
// collaborators through its own Frame imports.
func admitCaller(ctx context.Context) error {
	if _, managed := operation.ActorFrom(ctx); managed {
		return fmt.Errorf("%w: a backend calls collaborators through its own imports", plugin.ErrInvalid)
	}
	return nil
}

func (c *CommandCalls) Resolve(ctx context.Context, installation identity.InstallationID, digest framevalue.Digest, contribution plugin.ContributionID) ([]plugins.Collaborator, error) {
	return plugins.ResolveRequirements(ctx, c.framework, c.installations, c.selections, c.compositions, installation, digest, contribution)
}

func (c *CommandCalls) ResolvePoint(ctx context.Context, contract *plugincontract.Point, target plugincontract.PointContext, order []plugins.PointReference) ([]plugins.PointBinding, error) {
	return plugins.ResolvePoint(ctx, c.framework, c.installations, contract, target, order)
}

func (c *installedCall) Kind() frame.MethodKind { return c.method.Kind() }

func (c *installedCall) resolve(ctx context.Context) (plugins.ContributionBinding, error) {
	return c.calls.resolveContribution(ctx, c.request)
}

func (c *CommandCalls) resolveContribution(ctx context.Context, r plugins.CallRequest) (plugins.ContributionBinding, error) {
	snapshot, found, err := c.installations.Get(ctx, r.Installation)
	if err != nil {
		return plugins.ContributionBinding{}, err
	}
	if !found {
		return plugins.ContributionBinding{}, plugin.ErrNotFound
	}
	if snapshot.Selected.Digest() != r.Digest {
		return plugins.ContributionBinding{}, plugin.ErrStale
	}
	contribution, found := snapshot.Selected.Contribution(r.Contribution)
	if !found || contribution.Contract != r.Contract.Identity() {
		return plugins.ContributionBinding{}, plugin.ErrUnavailable
	}
	if !snapshot.Installation.ServerEnabled(contribution.Server) {
		return plugins.ContributionBinding{}, plugin.ErrDisabled
	}
	id, err := snapshot.Installation.ServerID(contribution.Server)
	if err != nil {
		return plugins.ContributionBinding{}, err
	}
	return plugins.ContributionBinding{InstallationID: r.Installation, Digest: r.Digest, ContributionID: contribution.ID, ServerID: id, ServerName: contribution.Server, Contract: contribution.Contract}, nil
}

func (c *installedCall) accepts(record plugin.CommandBinding) error {
	r := c.request
	if record.Provider.InstallationID != r.Installation || record.Provider.Digest != r.Digest || record.Contribution != r.Contribution || record.Contract != r.Contract.Identity() {
		return errors.Join(frame.ErrConflict, plugin.ErrCommandConflict)
	}
	return nil
}

func (c *installedCall) target(plugins.ContributionBinding) framecall.Target { return c.request.Target }

func (c *installedCall) route(send frame.Send[framevalue.JSON]) commandRoute {
	return commandRoute{send: send, method: c.request.Method, input: c.request.Input, resolve: c.resolve, target: c.target, accepts: c.accepts}
}

func (c *installedCall) Invoke(ctx context.Context, send frame.Send[framevalue.JSON]) (_ framevalue.JSON, returned error) {
	if c.method.Streaming() != (send != nil) {
		return framevalue.JSON{}, plugin.ErrInvalid
	}
	if c.Kind() == frame.Command {
		reply, err := invokeRawCommand(ctx, c.calls, c.route(send), framevalue.JSON.Validate)
		return reply.value, err
	}
	ctx, query, err := c.openQuery(ctx)
	if err != nil {
		return framevalue.JSON{}, err
	}
	defer func() { returned = errors.Join(returned, query.lease.Close()) }()
	invocation, err := frame.NewQueryInvocation(c.request.Method, c.request.Input)
	if err != nil {
		return framevalue.JSON{}, err
	}
	return invokeExport(ctx, query.lease, query.location.ContributionID.String(), invocation, send)
}

func invokeExport(ctx context.Context, lease *backend.Lease, export string, invocation frame.Invocation, send frame.Send[framevalue.JSON], scoped ...frame.Implementation) (framevalue.JSON, error) {
	var result framevalue.JSON
	err := lease.Call(ctx, export, func(ctx context.Context, service frame.Service) error {
		var err error
		if send == nil {
			result, err = service.Invoke(ctx, invocation)
		} else if streaming, ok := service.(frame.StreamingService); ok {
			result, err = streaming.Stream(ctx, invocation, send)
		} else {
			return frame.ErrContractMismatch
		}
		return err
	}, scoped...)
	return result, err
}

type openedQuery struct {
	location plugins.ContributionBinding
	lease    *backend.Lease
}

func (c *installedCall) openQuery(ctx context.Context) (context.Context, openedQuery, error) {
	location, err := c.resolve(ctx)
	if err != nil {
		return ctx, openedQuery{}, err
	}
	invocation, err := operation.Capture(ctx, c.request.Target)
	if err != nil {
		return ctx, openedQuery{}, err
	}
	if ctx, err = framecall.WithInvocation(ctx, invocation); err != nil {
		return ctx, openedQuery{}, err
	}
	lease, err := c.calls.backends.Borrow(ctx, location.ServerID)
	if err != nil {
		return ctx, openedQuery{}, err
	}
	return ctx, openedQuery{location: location, lease: lease}, nil
}

func refuseHostOwnedContract(reference string) error {
	switch reference {
	case runmaintenance.Reference:
		return fmt.Errorf("%w: completed Run work is dispatched by Runtime", plugin.ErrInvalid)
	case mcpconnector.Reference:
		return fmt.Errorf("%w: external MCP commands require a host-admitted launch grant", plugin.ErrInvalid)
	case skilllearning.Reference:
		return fmt.Errorf("%w: Skill governance requires a host-admitted library and review authority", plugin.ErrInvalid)
	case hookprovider.Reference:
		return fmt.Errorf("%w: lifecycle hook evaluation requires host-admitted project trust", plugin.ErrInvalid)
	default:
		return nil
	}
}

func admitCallRequest(request plugins.CallRequest, delivery plugins.Delivery) (frame.Method, error) {
	if request.Contract == nil {
		return frame.Method{}, plugin.ErrInvalid
	}
	if err := refuseHostOwnedContract(request.Contract.Config().Reference); err != nil {
		return frame.Method{}, err
	}
	if err := errors.Join(request.Installation.Validate(), request.Digest.Validate(), request.Contribution.Validate()); err != nil {
		return frame.Method{}, err
	}
	method, found := request.Contract.Method(request.Method)
	if !found {
		return frame.Method{}, plugin.ErrInvalid
	}
	if err := request.Target.Validate(); err != nil {
		return frame.Method{}, errors.Join(plugin.ErrInvalid, err)
	}
	if request.Target.Scope != method.Target() || request.Target.Scope == extension.ScopeInstallation && request.Target.Reference != request.Installation.String() {
		return frame.Method{}, plugin.ErrInvalid
	}
	if err := request.Input.Validate(); err != nil {
		return frame.Method{}, errors.Join(plugin.ErrInvalid, err)
	}
	if method.Kind() == frame.Query {
		if err := method.ValidateInput(request.Input); err != nil {
			return frame.Method{}, errors.Join(plugin.ErrInvalid, err)
		}
	}
	expected := plugins.Unary
	if method.Streaming() {
		expected = plugins.Streaming
	}
	if delivery != expected {
		return frame.Method{}, plugin.ErrInvalid
	}
	return method, nil
}

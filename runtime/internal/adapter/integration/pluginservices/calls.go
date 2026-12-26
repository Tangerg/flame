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

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type installedCall struct {
	calls   *CommandCalls
	request plugins.CallRequest
	method  frame.Method
}

func (c *CommandCalls) RetireCommand(ctx context.Context, id string, receipt operation.Reply[struct{}]) error {
	return c.routing.Retire(ctx, id, receipt)
}

func (c *CommandCalls) Prepare(ctx context.Context, request plugins.CallRequest, delivery plugins.Delivery) (plugins.Call, error) {
	if err := admitCaller(ctx); err != nil {
		return nil, err
	}
	method, err := c.admitCallRequest(request, delivery)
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
	source := plugin.ContributionSource{Installation: r.Installation, Release: r.Digest, Contribution: r.Contribution, Contract: r.Contract.Config().Reference, ContractDigest: r.Contract.Identity().Digest()}
	contribution, err := source.Active(snapshot)
	if err != nil {
		return plugins.ContributionBinding{}, err
	}
	return plugins.BindContribution(snapshot, contribution), nil
}

func (c *installedCall) target(identity.InstallationID) framecall.Target { return c.request.Target }

func (c *installedCall) Open(ctx context.Context) (plugins.OpenedCall, error) {
	if c.Kind() == frame.Command {
		return c.openCommand(ctx)
	}
	ctx, query, err := c.openQuery(ctx)
	if err != nil {
		return plugins.OpenedCall{}, err
	}
	invocation, err := frame.NewQueryInvocation(c.request.Method, c.request.Input)
	if err != nil {
		query.lease.Release(ctx)
		return plugins.OpenedCall{}, err
	}
	invoke := consumedOnce(ctx, func() { query.lease.Release(ctx) }, func(send frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
		defer query.lease.Release(ctx)
		return answerQuery(ctx, query, invocation, send)
	})
	return plugins.OpenedCall{Invoke: invoke}, nil
}

// openCommand has recorded the command once it returns. One whose caller leaves
// before consuming it was never sent, and its plugin says so.
func (c *installedCall) openCommand(ctx context.Context) (plugins.OpenedCall, error) {
	command, err := c.calls.openCommand(ctx, commandRoute{streaming: c.method.Streaming(), method: c.request.Method, input: c.request.Input, resolve: c.resolve, target: c.target})
	if err != nil {
		return plugins.OpenedCall{}, err
	}
	invoke := consumedOnce(ctx, func() { command.release(ctx) }, func(send frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
		receipt, err := command.run(ctx, send, nil)
		if err != nil {
			return framevalue.JSON{}, err
		}
		return receipt.End.Result()
	})
	return plugins.OpenedCall{Invoke: invoke, Dispatched: command.lease != nil}, nil
}

// Replay answers a command that was recorded before. It needs nothing of the
// release that accepted the command, which may be gone.
func (c *CommandCalls) Replay(record plugin.CommandRecord) plugins.Call {
	return recordedCall{calls: c, record: record}
}

type recordedCall struct {
	calls  *CommandCalls
	record plugin.CommandRecord
}

func (recordedCall) Kind() frame.MethodKind { return frame.Command }

func (c recordedCall) Open(ctx context.Context) (plugins.OpenedCall, error) {
	if err := admitCaller(ctx); err != nil {
		return plugins.OpenedCall{}, err
	}
	return plugins.OpenedCall{Invoke: func(frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
		receipt, err := c.calls.observe(ctx, c.record)
		if err != nil {
			return framevalue.JSON{}, err
		}
		return receipt.End.Result()
	}}, nil
}

// Receipt reads how a recorded command ended, or only its phase once the reply
// can no longer be read.
func (c *CommandCalls) Receipt(ctx context.Context, record plugin.CommandRecord) (plugins.CommandReceipt, error) {
	if err := admitCaller(ctx); err != nil {
		return plugins.CommandReceipt{}, err
	}
	receipt, err := c.observe(ctx, record)
	if errors.Is(err, plugin.ErrReceiptUnavailable) {
		err = nil
	}
	return receipt, err
}

// consumedOnce hands an opened call to its consumer, or to abandon when the
// caller leaves first.
func consumedOnce(ctx context.Context, abandon func(), invoke plugins.Invocation) plugins.Invocation {
	take := context.AfterFunc(ctx, abandon)
	return func(send frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
		if !take() {
			if err := context.Cause(ctx); err != nil {
				return framevalue.JSON{}, err
			}
			return framevalue.JSON{}, frame.ErrConflict
		}
		return invoke(send)
	}
}

func answerQuery(ctx context.Context, query openedQuery, invocation frame.Invocation, send frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
	var result framevalue.JSON
	err := query.lease.Query(ctx, query.location.ContributionID.String(), func(ctx context.Context, service frame.Service) error {
		var err error
		if send == nil {
			result, err = service.Invoke(ctx, invocation)
		} else {
			result, err = service.Stream(ctx, invocation, send)
		}
		return err
	})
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
	lease, err := borrowContribution(ctx, c.calls.backends, location)
	if err != nil {
		return ctx, openedQuery{}, err
	}
	return ctx, openedQuery{location: location, lease: lease}, nil
}

func (c *CommandCalls) Audience(reference string, method frame.Method) plugins.Audience {
	if method.Target() == extension.ScopeCall || c.hostOperations.Reserved(reference, method.Name()) {
		return plugins.Host
	}
	return plugins.Professional
}

func (c *CommandCalls) admitCallRequest(request plugins.CallRequest, delivery plugins.Delivery) (frame.Method, error) {
	if request.Contract == nil {
		return frame.Method{}, plugin.ErrInvalid
	}
	if err := errors.Join(request.Installation.Validate(), request.Digest.Validate(), request.Contribution.Validate()); err != nil {
		return frame.Method{}, err
	}
	method, found := request.Contract.Method(request.Method)
	if !found {
		return frame.Method{}, plugins.ErrUnknownOperation
	}
	if c.Audience(request.Contract.Config().Reference, method) == plugins.Host {
		return frame.Method{}, plugins.ErrAudienceForbidden
	}
	if err := request.Target.Validate(); err != nil {
		return frame.Method{}, errors.Join(plugins.ErrTarget, err)
	}
	if request.Target.Scope != method.Target() || request.Target.Scope == extension.ScopeInstallation && request.Target.Reference != request.Installation.String() {
		return frame.Method{}, plugins.ErrTarget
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
		return frame.Method{}, plugins.ErrDelivery
	}
	return method, nil
}

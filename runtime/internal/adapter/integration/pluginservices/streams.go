package pluginservices

import (
	"context"
	"errors"
	"iter"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// errStreamAbandoned ends a stream whose consumer stopped reading.
var errStreamAbandoned = errors.New("managed plugin: stream consumer stopped")

type installedStream struct{ installedCall }

func (c *CommandCalls) PrepareStream(ctx context.Context, request plugins.CallRequest) (plugins.StreamCall, error) {
	if err := admitCaller(ctx); err != nil {
		return nil, err
	}
	method, err := admitCallRequest(request, streamedCall)
	if err != nil {
		return nil, err
	}
	return &installedStream{installedCall: installedCall{calls: c, request: request, method: method}}, nil
}

func (c *installedStream) Stream(ctx context.Context) iter.Seq2[plugins.StreamEvent, error] {
	return func(yield func(plugins.StreamEvent, error) bool) {
		stream := c.streamCommand
		if c.Kind() == frame.Query {
			stream = c.streamQuery
		}
		if err := stream(ctx, yield); err != nil {
			yield(plugins.StreamEvent{}, err)
		}
	}
}

func (c *installedStream) streamCommand(ctx context.Context, yield func(plugins.StreamEvent, error) bool) error {
	record, err := c.calls.admitCommandRoute(ctx, c.route(), streamedCall)
	if err != nil {
		return err
	}
	ctx, command, err := c.calls.openCommand(ctx, record)
	if err != nil {
		return err
	}
	defer command.close()
	settle := func(result framevalue.JSON, err error) error {
		result, err = command.settle(ctx, result, err, framevalue.JSON.Validate)
		if err != nil {
			return err
		}
		yield(plugins.StreamEvent{Kind: plugins.StreamResult, Value: result}, nil)
		return nil
	}
	if command.record.Phase != plugin.CommandPrepared {
		return settle(command.readReceipt(ctx))
	}
	if err := command.dispatch(ctx); err != nil {
		return err
	}
	invocation, err := command.invocation()
	if err != nil {
		return err
	}
	result, err := streamExport(ctx, command.lease, command.record.Contribution.String(), invocation, yield)
	if errors.Is(err, errStreamAbandoned) {
		return nil
	}
	return settle(result, err)
}

func (c *installedStream) streamQuery(ctx context.Context, yield func(plugins.StreamEvent, error) bool) error {
	ctx, query, err := c.openQuery(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = query.lease.Close() }()
	invocation, err := frame.NewQueryInvocation(c.request.Method, c.request.Input)
	if err != nil {
		return err
	}
	result, err := streamExport(ctx, query.lease, query.location.ContributionID.String(), invocation, yield)
	if errors.Is(err, errStreamAbandoned) {
		return nil
	}
	if err != nil {
		return err
	}
	yield(plugins.StreamEvent{Kind: plugins.StreamResult, Value: result}, nil)
	return nil
}

func streamExport(ctx context.Context, lease *backend.Lease, export string, invocation frame.Invocation, yield func(plugins.StreamEvent, error) bool) (framevalue.JSON, error) {
	var result framevalue.JSON
	err := lease.Call(ctx, export, func(ctx context.Context, service frame.Service) error {
		streaming, ok := service.(frame.StreamingService)
		if !ok {
			return frame.ErrContractMismatch
		}
		var err error
		result, err = streaming.Stream(ctx, invocation, func(_ context.Context, chunk framevalue.JSON) error {
			if !yield(plugins.StreamEvent{Kind: plugins.StreamChunk, Value: chunk}, nil) {
				return errStreamAbandoned
			}
			return nil
		})
		return err
	})
	return result, err
}

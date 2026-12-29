package pluginservices

import (
	"context"
	"errors"
	"iter"
	"sync"

	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

const refusalObserverContract = "observer_contract"

type continuationState uint8

const (
	awaitingContinuation continuationState = iota
	runningContinuation
	settledContinuation
)

type observedChunk struct {
	delta        *chat.ResponseDelta
	wire         framevalue.JSON
	acknowledged chan struct{}
}

type observedContinuation struct {
	mu        sync.Mutex
	request   framevalue.JSON
	id        string
	state     continuationState
	failure   error
	violation error
	pending   *observedChunk
}

func (c *observedContinuation) enter(id string, request chat.Request) error {
	input, err := framevalue.EncodeJSON(request)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != awaitingContinuation || id != c.id || err != nil || input != c.request {
		c.violation = errors.Join(err, &frame.Refusal{Code: refusalObserverContract, Message: "transparent observer cannot repeat or change its continuation"})
		return c.violation
	}
	c.state = runningContinuation
	return nil
}

func (c *observedContinuation) finish(failure error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failure = failure
	c.state = settledContinuation
}

func (c *observedContinuation) outcome(observerErr error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	observerErr = errors.Join(observerErr, c.violation)
	switch c.state {
	case awaitingContinuation:
		if observerErr == nil {
			observerErr = errors.New("model observer omitted its captured continuation")
		}
		return notExecuted(observerErr)
	case settledContinuation:
		if observerErr == nil {
			return c.failure
		}
		kind := coreinvocation.ClassifyFailure(c.failure)
		if kind == coreinvocation.FailureNone {
			kind = coreinvocation.FailureFailed
		}
		return &coreinvocation.Failure{Kind: kind, Cause: errors.Join(c.failure, observerErr)}
	default:
		return errors.Join(errors.New("model observer continuation did not settle"), observerErr)
	}
}

func notExecuted(cause error) error {
	return &coreinvocation.Failure{Kind: coreinvocation.FailureNotExecuted, Cause: cause}
}

func (c *observedContinuation) relay(ctx context.Context, stream iter.Seq2[*chat.ResponseDelta, error], yield func(*chat.ResponseDelta, error) bool) {
	var accumulated chat.ResponseAccumulator
	failure := errStreamUnconfirmed
	defer func() { c.finish(failure) }()
	if stream == nil {
		failure = chat.ErrNilStream
		yield(nil, failure)
		return
	}
	for delta, err := range stream {
		if err == nil {
			err = accumulated.Add(delta)
		}
		if err != nil {
			failure = err
			yield(nil, err)
			return
		}
		chunk, err := c.captureChunk(delta)
		if err != nil {
			failure = err
			yield(nil, err)
			return
		}
		if !yield(delta, nil) {
			return
		}
		select {
		case <-chunk.acknowledged:
		case <-ctx.Done():
			failure = errors.Join(failure, context.Cause(ctx))
			return
		}
	}
	_, failure = accumulated.Response()
}

func (c *observedContinuation) captureChunk(delta *chat.ResponseDelta) (*observedChunk, error) {
	wire, err := framevalue.EncodeJSON(delta)
	if err != nil {
		return nil, err
	}
	// The observer and the original consumer can run concurrently.
	chunk := &observedChunk{delta: delta.Clone(), wire: wire, acknowledged: make(chan struct{})}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pending = chunk
	return chunk, nil
}

func (c *observedContinuation) matchChunk(wire framevalue.JSON) (*observedChunk, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending == nil || wire != c.pending.wire {
		return nil, errors.New("model observer changed or reordered its captured chunk")
	}
	return c.pending, nil
}

func (c *observedContinuation) acknowledgeChunk(chunk *observedChunk) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pending = nil
	close(chunk.acknowledged)
}

func (c *observedContinuation) forward(ctx context.Context, lease *backendadapter.Lease, export string, invocation frame.Invocation, next frame.Implementation, sender *modelStreamSender) error {
	return lease.Call(ctx, export, func(ctx context.Context, service frame.Service) error {
		_, err := service.Stream(ctx, invocation, func(_ context.Context, encoded framevalue.JSON) error {
			chunk, err := c.matchChunk(encoded)
			if err != nil {
				return err
			}
			if !sender.send(chunk.delta) {
				return errStreamAbandoned
			}
			c.acknowledgeChunk(chunk)
			return nil
		})
		return err
	}, next)
}

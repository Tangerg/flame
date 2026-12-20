package delivery

import (
	"context"
	"errors"
	"iter"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/flame/runtime/internal/completion"
	"github.com/Tangerg/frame/sdk/go"
)

func (e *Endpoint) AcceptsInvocations() bool { return e.invocations.lifetime.Err() == nil }

func (e *Endpoint) AwaitShutdown(ctx context.Context) error {
	return completion.Wait(ctx, e.invocations.done)
}

var errRuntimeStopping = errors.New("runtime is shutting down")

type invocationGroup struct {
	lifetime context.Context
	mu       sync.Mutex
	active   sync.WaitGroup
	done     chan struct{}
}

func newInvocationGroup(lifetime context.Context) *invocationGroup {
	group := &invocationGroup{
		lifetime: lifetime,
		done:     make(chan struct{}),
	}
	context.AfterFunc(lifetime, func() {
		// An attachment may already have checked lifetime under this lock.
		group.mu.Lock()
		group.mu.Unlock()
		group.active.Wait()
		close(group.done)
	})
	return group
}

func (i *invocationGroup) attach(parent context.Context) (context.Context, func(), error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if err := frame.ContextError(i.lifetime); err != nil {
		return nil, nil, err
	}
	if err := frame.ContextError(parent); err != nil {
		return nil, nil, err
	}

	ctx, cancel := context.WithCancelCause(parent)
	stop := context.AfterFunc(i.lifetime, func() { cancel(errRuntimeStopping) })
	i.active.Add(1)
	return ctx, func() {
		stop()
		cancel(nil)
		i.active.Done()
	}, nil
}

func streamCancellation(ctx context.Context, kind OperationKind) error {
	err := frame.ContextError(ctx)
	if err == nil || context.Cause(ctx) != errRuntimeStopping {
		return err
	}
	failure := projectError(err)
	if kind == OperationSubscription {
		failure = protocol.NewFailure(protocol.ErrUnavailable, errRuntimeStopping.Error(), err)
	}
	return protocol.NewStreamError(failure, operation.RequestID(ctx), kind == OperationSubscription)
}

func ownStream(
	ctx context.Context,
	kind OperationKind,
	events iter.Seq2[any, error],
	release func(),
) iter.Seq2[any, error] {
	var (
		mu      sync.Mutex
		claimed bool
	)
	run := func(yield func(any, error) bool) {
		defer release()
		events(yield)
	}

	stopAbandon := context.AfterFunc(ctx, func() {
		mu.Lock()
		if claimed {
			mu.Unlock()
			return
		}
		claimed = true
		mu.Unlock()
		run(func(any, error) bool { return false })
	})

	return func(yield func(any, error) bool) {
		mu.Lock()
		if err := streamCancellation(ctx, kind); err != nil {
			mu.Unlock()
			yield(nil, err)
			return
		}
		if claimed {
			mu.Unlock()
			return
		}
		claimed = true
		mu.Unlock()
		stopAbandon()
		run(yield)
	}
}

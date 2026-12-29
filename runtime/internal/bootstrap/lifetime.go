package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/Tangerg/flame/runtime/internal/completion"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	frame "github.com/Tangerg/frame/sdk/go"
)

type runtimeLifetime struct {
	delivery    *delivery.Endpoint
	stopRuntime context.CancelFunc
	workersDone <-chan struct{}

	context  context.Context
	closeMu  sync.Mutex
	shutdown *shutdownAttempt

	goalDriver      shutdownComponent
	mcpCoordinator  shutdownComponent
	runSegments     shutdownComponent
	executor        shutdownComponent
	runEffectTasks  taskOwner
	resources       []func(context.Context) error
	frameworkCauses *frame.CloseCauses
}

func newRuntimeLifetime(parent context.Context, resources []io.Closer) *runtimeLifetime {
	ctx, stop := context.WithCancel(parent)
	l := &runtimeLifetime{context: ctx, stopRuntime: stop}
	for _, resource := range resources {
		l.onClose(resource.Close)
	}
	return l
}

type shutdownAttempt struct {
	done    chan struct{}
	settled bool
	err     error
}

func (a *shutdownAttempt) completed() bool {
	select {
	case <-a.done:
		return true
	default:
		return false
	}
}

type shutdownComponent interface {
	BeginShutdown()
	AwaitShutdown(ctx context.Context) error
}

type taskOwner interface {
	Drain(ctx context.Context) error
	Cancel()
	Wait(ctx context.Context) error
}

const runEffectDrainTimeout = 5 * time.Second

func (i *Instance) Close() error {
	return i.Shutdown(context.Background())
}

func (i *Instance) Shutdown(ctx context.Context) error {
	return i.lifetime.awaitShutdown(ctx)
}

func (l *runtimeLifetime) awaitShutdown(ctx context.Context) (err error) {
	defer func() {
		if l.frameworkCauses != nil {
			if cause := l.frameworkCauses.Err(); cause != nil && !errors.Is(err, cause) {
				err = errors.Join(err, cause)
			}
		}
	}()
	attempt := l.beginShutdown()
	if err := completion.Wait(ctx, attempt.done); err != nil {
		return err
	}
	return attempt.err
}

func (l *runtimeLifetime) beginShutdown() *shutdownAttempt {
	l.closeMu.Lock()
	defer l.closeMu.Unlock()
	if current := l.shutdown; current != nil && (!current.completed() || current.settled) {
		return current
	}
	first := l.shutdown == nil
	if first {
		l.stopRuntime()
	}
	attempt := &shutdownAttempt{done: make(chan struct{})}
	l.shutdown = attempt
	go l.runShutdown(attempt, first)
	return attempt
}

func (l *runtimeLifetime) runShutdown(attempt *shutdownAttempt, first bool) {
	ownerCtx := context.WithoutCancel(l.context)
	components := []shutdownComponent{
		l.goalDriver,
		l.mcpCoordinator,
		l.runSegments,
	}
	if first {
		// Accepted invocations may await component-owned work, so cancel the
		// components before waiting for delivery to drain.
		for _, component := range components {
			if component != nil {
				component.BeginShutdown()
			}
		}
	}
	if err := l.joinWork(ownerCtx, components); err != nil {
		l.finishShutdown(attempt, false, err)
		return
	}
	var releaseErrors []error
	for _, release := range slices.Backward(l.resources) {
		releaseErrors = append(releaseErrors, closeResource(ownerCtx, release))
	}
	l.resources = nil
	l.finishShutdown(attempt, true, errors.Join(releaseErrors...))
}

func (l *runtimeLifetime) joinWork(ownerCtx context.Context, components []shutdownComponent) error {
	if err := completion.Wait(ownerCtx, l.workersDone); err != nil {
		return err
	}
	var errs []error
	for _, component := range components {
		if component != nil {
			errs = append(errs, component.AwaitShutdown(ownerCtx))
		}
	}
	if l.runEffectTasks != nil {
		errs = append(errs, l.drainRunEffects(ownerCtx))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	if l.delivery != nil {
		if err := l.delivery.AwaitShutdown(ownerCtx); err != nil {
			return err
		}
	}
	if l.executor != nil {
		l.executor.BeginShutdown()
		return l.executor.AwaitShutdown(ownerCtx)
	}
	return nil
}

func (l *runtimeLifetime) drainRunEffects(ownerCtx context.Context) error {
	drainCtx, cancelDrain := context.WithTimeout(ownerCtx, runEffectDrainTimeout)
	// Effects that outlast the drain are canceled and awaited below.
	_ = l.runEffectTasks.Drain(drainCtx)
	cancelDrain()
	l.runEffectTasks.Cancel()
	return l.runEffectTasks.Wait(ownerCtx)
}

func (l *runtimeLifetime) onClose(release func() error) {
	l.resources = append(l.resources, func(context.Context) error { return release() })
}

func closeResource(ctx context.Context, release func(context.Context) error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("runtime: teardown step panicked: %v\n%s", recovered, debug.Stack())
		}
	}()
	return release(ctx)
}

func (l *runtimeLifetime) finishShutdown(attempt *shutdownAttempt, settled bool, err error) {
	l.closeMu.Lock()
	defer l.closeMu.Unlock()
	attempt.err = err
	attempt.settled = settled
	close(attempt.done)
}

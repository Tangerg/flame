package runs

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/completion"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
)

const runCleanupTimeout = 5 * time.Second

type runTreeOwner struct {
	observation   sync.Mutex
	registry      *registry
	rootRunID     identity.RunID
	segmentID     identity.SegmentID
	cancel        context.CancelFunc
	done          chan struct{}
	completionErr error

	mu         sync.Mutex
	endings    map[identity.RunID]*runEnding
	activation segmentActivation
	interrupt  interruptBoundary
}

type runEnding struct {
	committed chan struct{}
	terminal  *run.Run
}

// A stop accepted before activation leaves the Segment without an executor.
// Readers wait on done before using either result.
type segmentActivation struct {
	done     chan struct{}
	executor *ExecutorRef
	err      error
}

func (a *segmentActivation) resolve(executor *ExecutorRef, err error) {
	a.executor, a.err = executor, err
	close(a.done)
}

func (a *segmentActivation) wait(ctx context.Context) (*ExecutorRef, error) {
	if err := completion.Wait(ctx, a.done); err != nil {
		return nil, err
	}
	if a.err != nil {
		return nil, fmt.Errorf("%w: segment activation failed: %w", ErrRunFinished, a.err)
	}
	return a.executor, nil
}

type interruptBoundary struct {
	parked *run.Run
	active chan struct{}
}

func (r *runTreeOwner) canceling() bool {
	_, canceling := r.registry.cancellation(r.rootRunID, r.rootRunID)
	return canceling
}

// After a failed activation the pump still owns the terminal projection.
// Only an active executor can take a cancellation.
func (r *runTreeOwner) cancellationTarget(ctx context.Context) (*ExecutorRef, error) {
	if err := completion.Wait(ctx, r.activation.done); err != nil {
		return nil, err
	}
	if r.activation.executor == nil {
		return nil, nil
	}
	r.mu.Lock()
	boundary := r.interrupt.active
	r.mu.Unlock()
	if err := completion.Wait(ctx, boundary); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.interrupt.parked != nil {
		return nil, nil
	}
	return r.activation.executor, nil
}

func (r *runTreeOwner) commitInterrupt(ctx context.Context, commit func(context.Context) (*run.Run, error)) (committed bool, err error) {
	r.mu.Lock()
	if r.canceling() {
		r.mu.Unlock()
		return false, nil
	}
	if r.interrupt.parked != nil || r.interrupt.active != nil {
		r.mu.Unlock()
		return false, errors.New("runs: interrupt boundary already resolved")
	}
	inflight := make(chan struct{})
	r.interrupt.active = inflight
	r.mu.Unlock()

	parked, err := commit(ctx)
	r.mu.Lock()
	if err == nil {
		r.interrupt.parked = parked
	}
	close(inflight)
	r.interrupt.active = nil
	r.mu.Unlock()
	if err != nil {
		return false, err
	}
	return true, nil
}

// ended closes once the terminal state of the Run is committed.
func (r *runTreeOwner) ended(runID identity.RunID) <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.endingLocked(runID).committed
}

func (r *runTreeOwner) endingLocked(runID identity.RunID) *runEnding {
	ending := r.endings[runID]
	if ending == nil {
		ending = &runEnding{committed: make(chan struct{})}
		r.endings[runID] = ending
	}
	return ending
}

func (r *runTreeOwner) recordTerminalRun(terminal run.Run) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ending := r.endingLocked(terminal.ID())
	if ending.terminal != nil {
		panic(fmt.Sprintf("runs: Run %q committed more than one terminal snapshot", terminal.ID()))
	}
	ending.terminal = &terminal
	close(ending.committed)
}

func (r *runTreeOwner) terminalRun(runID identity.RunID) *run.Run {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.endingLocked(runID).terminal
}

func runCleanupContext(base context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(base), runCleanupTimeout)
}

// The same Run can resume before a Goal driver wakes up. Read the
// boundary committed by this owner, after it has released admission.
func (r *runTreeOwner) waitRoot(ctx context.Context, id identity.RunID) (*run.Run, error) {
	if err := completion.Wait(ctx, r.done); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if terminal := r.endingLocked(id).terminal; terminal != nil {
		return terminal, r.completionErr
	}
	if parked := r.interrupt.parked; parked != nil && parked.ID() == id {
		return parked, r.completionErr
	}
	return nil, errors.Join(errors.New("runs: root settled without a committed boundary"), r.completionErr)
}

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

type activationPhase uint8

const (
	activationPending activationPhase = iota
	activationStarted
	activationResolved
	activationSuppressed
)

type segmentActivation struct {
	done  chan struct{}
	phase activationPhase
	err   error
}

type interruptBoundary struct {
	parked *run.Run
	active chan struct{}
}

func newRunTreeOwner(registry *registry, rootRunID identity.RunID, cancel context.CancelFunc) *runTreeOwner {
	return &runTreeOwner{
		registry:   registry,
		rootRunID:  rootRunID,
		cancel:     cancel,
		done:       make(chan struct{}),
		endings:    make(map[identity.RunID]*runEnding),
		activation: segmentActivation{done: make(chan struct{})},
	}
}

func (r *runTreeOwner) canceling() bool {
	_, canceling := r.registry.cancellation(r.rootRunID, r.rootRunID)
	return canceling
}

func (r *runTreeOwner) beginExecution(
	ctx context.Context,
	begin func(context.Context) error,
) (canceled bool, err error) {
	r.mu.Lock()
	if r.activation.phase != activationPending {
		r.mu.Unlock()
		return false, errors.New("runs: segment activation already resolved")
	}
	if r.canceling() {
		r.activation.phase = activationSuppressed
		close(r.activation.done)
		r.mu.Unlock()
		return true, nil
	}
	r.activation.phase = activationStarted
	r.mu.Unlock()

	if begin != nil {
		err = begin(ctx)
	}
	r.mu.Lock()
	r.activation.err = err
	r.activation.phase = activationResolved
	close(r.activation.done)
	r.mu.Unlock()
	return false, err
}

// A Run is durably Running before its executor activates, so steer waits here
// instead of misreading the activation window as a finished Run.
func (r *runTreeOwner) awaitActivation(ctx context.Context) error {
	select {
	case <-r.activation.done:
	case <-ctx.Done():
		return context.Cause(ctx)
	}
	r.mu.Lock()
	activationErr := r.activation.err
	r.mu.Unlock()
	if activationErr != nil {
		return fmt.Errorf("%w: segment activation failed: %w", ErrRunFinished, activationErr)
	}
	return nil
}

// executing waits for an activation or a waiting boundary in progress and
// reports whether an executor is left that can still take a cancellation.
func (r *runTreeOwner) executing(ctx context.Context) (bool, error) {
	if err := completion.Wait(ctx, r.activation.done); err != nil {
		return false, err
	}
	r.mu.Lock()
	boundary := r.interrupt.active
	r.mu.Unlock()
	if err := completion.Wait(ctx, boundary); err != nil {
		return false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.activation.phase == activationResolved && r.activation.err == nil && r.interrupt.parked == nil, nil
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

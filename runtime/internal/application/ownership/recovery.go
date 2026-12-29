package ownership

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/Tangerg/flame/runtime/internal/telemetry"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/samber/lo"
)

const maxRecoveryRetry = 30 * time.Second

// ErrRecoveryPending reports startup recovery that waits for an original source.
var ErrRecoveryPending = errors.New("ownership recovery: waiting for an original source")

type RunRecovery interface {
	Reconcile(ctx context.Context) error
}

type GoalRecovery interface {
	Reconcile(ctx context.Context) error
	// Unsettled is signaled when a Goal drive ends without settling its Goal.
	Unsettled() <-chan struct{}
}

type RecoveryCoordinator struct {
	runs  RunRecovery
	goals GoalRecovery
	gate  *Gate
	wake  chan struct{}
}

func NewRecovery(runs RunRecovery, goals GoalRecovery, gate *Gate) (*RecoveryCoordinator, error) {
	if lo.IsNil(runs) {
		return nil, errors.New("ownership recovery: run reconciler is required")
	}
	if lo.IsNil(goals) {
		return nil, errors.New("ownership recovery: goal reconciler is required")
	}
	if gate == nil {
		return nil, errors.New("ownership recovery: admission gate is required")
	}
	return &RecoveryCoordinator{runs: runs, goals: goals, gate: gate, wake: make(chan struct{}, 1)}, nil
}

// Wake reports that an original source a parked or pending execution depends
// on may have changed.
func (c *RecoveryCoordinator) Wake() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Reconcile runs one pass over Runs and Goals whose owner is gone.
func (c *RecoveryCoordinator) Reconcile(ctx context.Context) error {
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	if err := c.runs.Reconcile(ctx); err != nil {
		return fmt.Errorf("ownership recovery: reconcile runs: %w", errors.Join(err, frame.ContextError(ctx)))
	}
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	if err := c.goals.Reconcile(ctx); err != nil {
		return fmt.Errorf("ownership recovery: reconcile goals: %w", errors.Join(err, frame.ContextError(ctx)))
	}
	return nil
}

// RunWorker repeats startup until it completes, then reconciles only when an
// owner reports unsettled ownership, releases a Session that recovery skipped,
// or a source changes. A failed pass is retried with backoff because nothing
// announces that its cause has cleared.
func (c *RecoveryCoordinator) RunWorker(ctx context.Context, startup func(context.Context) error) {
	started := false
	failures := 0
	for {
		var err error
		if started {
			err = c.pass(ctx, c.Reconcile)
		} else {
			err = c.pass(ctx, startup)
			started = err == nil
		}
		var retry <-chan time.Time
		switch {
		case err == nil, errors.Is(err, ErrRecoveryPending):
			failures = 0
		case ctx.Err() != nil:
			return
		default:
			if failures == 0 {
				slog.ErrorContext(ctx, "ownership recovery: pass failed", telemetry.Error(err))
			}
			retry = time.After(min(time.Second<<min(failures, 5), maxRecoveryRetry))
			failures++
		}
		select {
		case <-ctx.Done():
			return
		case <-c.wake:
		case <-c.gate.recoveryDue:
		case <-c.goals.Unsettled():
		case <-retry:
		}
	}
}

func (c *RecoveryCoordinator) pass(ctx context.Context, reconcile func(context.Context) error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("ownership recovery: pass panicked: %v\n%s", recovered, debug.Stack())
		}
	}()
	return reconcile(ctx)
}

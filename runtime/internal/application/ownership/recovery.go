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

type RunRecovery interface {
	Reconcile(ctx context.Context) error
}

type GoalRecovery interface {
	Reconcile(ctx context.Context) error
	// Unsettled is signaled when a Goal drive ends without settling its Goal.
	Unsettled() <-chan struct{}
}

type RecoveryCoordinator struct {
	prepare func(context.Context) error
	runs    RunRecovery
	goals   GoalRecovery
	gate    *Gate
	wake    chan struct{}
}

func NewRecovery(prepare func(context.Context) error, runs RunRecovery, goals GoalRecovery, gate *Gate) (*RecoveryCoordinator, error) {
	if prepare == nil {
		return nil, errors.New("ownership recovery: preparation is required")
	}
	if lo.IsNil(runs) {
		return nil, errors.New("ownership recovery: run reconciler is required")
	}
	if lo.IsNil(goals) {
		return nil, errors.New("ownership recovery: goal reconciler is required")
	}
	if gate == nil {
		return nil, errors.New("ownership recovery: admission gate is required")
	}
	return &RecoveryCoordinator{prepare: prepare, runs: runs, goals: goals, gate: gate, wake: make(chan struct{}, 1)}, nil
}

// Wake reports that an original source a parked or pending execution depends
// on may have changed.
func (c *RecoveryCoordinator) Wake() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Startup calls Reconcile once before handing further passes to RunWorker.
// Notices arriving during a pass stay queued for the next one.
func (c *RecoveryCoordinator) Reconcile(ctx context.Context) error {
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	if c.prepare != nil {
		if err := c.prepare(ctx); err != nil {
			return err
		}
		c.prepare = nil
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

// A busy owner or missing source will announce a change. Only a failed pass
// needs a timer because nothing announces that its cause has cleared.
func (c *RecoveryCoordinator) RunWorker(ctx context.Context) {
	failures := 0
	var retry <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.wake:
		case <-c.gate.recoveryDue:
		case <-c.goals.Unsettled():
		case <-retry:
		}
		err := c.pass(ctx)
		if err == nil {
			retry, failures = nil, 0
			continue
		}
		if ctx.Err() != nil {
			return
		}
		if failures == 0 {
			slog.ErrorContext(ctx, "ownership recovery: pass failed", telemetry.Error(err))
		}
		retry = time.After(min(time.Second<<min(failures, 5), maxRecoveryRetry))
		failures++
	}
}

func (c *RecoveryCoordinator) pass(ctx context.Context) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("ownership recovery: pass panicked: %v\n%s", recovered, debug.Stack())
		}
	}()
	return c.Reconcile(ctx)
}

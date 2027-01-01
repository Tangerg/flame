package runs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/completion"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
)

const runCleanupTimeout = 5 * time.Second

type runTreeOwner struct {
	registry      *registry
	routes        *executorRoutes
	cancel        context.CancelFunc
	done          chan struct{}
	completionErr error
	activation    segmentActivation
}

// A stop accepted before activation leaves the Segment without an executor, and
// Runtime's own work never has one. Readers wait on done before using either result.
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
		return nil, fmt.Errorf("%w: segment activation failed: %w", ErrFinished, a.err)
	}
	return a.executor, nil
}

func (r *runTreeOwner) canceling() bool {
	root := r.routes.root.runID
	return r.registry.cancellation(root, root) != nil
}

func runCleanupContext(base context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(base), runCleanupTimeout)
}

// The same Run can resume before a Goal driver wakes up. Read the
// boundary committed by this owner, after it has released admission.
func (r *runTreeOwner) waitRoot(ctx context.Context) (*run.Run, error) {
	if err := completion.Wait(ctx, r.done); err != nil {
		return nil, err
	}
	if boundary := r.routes.root.boundary; boundary != nil {
		return boundary, r.completionErr
	}
	return nil, errors.Join(errors.New("runs: root settled without a committed boundary"), r.completionErr)
}

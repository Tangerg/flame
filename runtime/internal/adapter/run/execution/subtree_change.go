package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	scoperun "github.com/Tangerg/scope/agent/run"
)

// The caller that owns Run admission also owns the decision to apply or
// discard this claim. A storage deadline can pass after the commit.
type subtreeClaim struct {
	session    *interactionSession
	control    scoperun.Cancellation
	checkpoint runs.ExecutorCheckpoint
	done       chan struct{}
}

func (c *subtreeClaim) Discard() {
	state := &c.session.state
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.subtree != c || state.boundary == interactionBoundarySubtreeApplying {
		return
	}
	state.subtree = nil
	state.boundary = interactionBoundaryWaiting
	close(c.done)
}

func (c *subtreeClaim) Apply(ctx context.Context, disposition runs.WaitingSubtreeDisposition) error {
	session := c.session
	if err := c.commitProjection(); err != nil {
		return err
	}
	// Scope accepts cancellation irrevocably. Only a committed Run decision
	// may submit it, even when the original writer's deadline has passed.
	err := session.settleWaitingSubtree(ctx, c.control)
	session.state.mu.Lock()
	session.state.subtree = nil
	switch {
	case err != nil:
		session.state.boundary = interactionBoundaryRecovery
	case disposition == runs.WaitingSubtreeStaysWaiting:
		session.state.boundary = interactionBoundaryWaiting
	default:
		// Open projection before the parent's next model request can consume
		// the canceled child's result in the replacement Segment.
		session.segmentClock.start()
		session.state.continueExecution()
	}
	close(c.done)
	session.state.mu.Unlock()

	if err != nil || disposition == runs.WaitingSubtreeStaysWaiting {
		return err
	}
	session.lifetime.wakeState()
	return session.resumeTree(ctx)
}

func (c *subtreeClaim) commitProjection() error {
	session := c.session
	session.delegateSettlement.Lock()
	defer session.delegateSettlement.Unlock()

	state := &session.state
	state.mu.Lock()
	if state.phase == interactionFinished || state.subtree != c || state.boundary != interactionBoundarySubtreePrepared {
		state.mu.Unlock()
		return runs.ErrExecutionClaimed
	}
	state.boundary = interactionBoundarySubtreeApplying
	state.waitingCheckpoint = c.checkpoint
	state.mu.Unlock()
	session.retireSubtree(c.control.Target)
	return nil
}

func (i *interactionSession) retireSubtree(target scoperun.ProcessID) {
	i.state.mu.Lock()
	var retired []*managedDelegateCall
	for id, child := range i.state.delegateChildren {
		if target.Contains(id) {
			retired = append(retired, child)
		}
	}
	i.state.mu.Unlock()

	// Child admission can acquire the session lock with a child already held.
	for _, child := range retired {
		child.markProjected()
	}
}

func (i *interactionSession) settleWaitingSubtree(ctx context.Context, control scoperun.Cancellation) error {
	ctx, cancel := i.lifetime.publicationContext(ctx)
	defer cancel()
	ctx, cancelDeadline := context.WithTimeout(ctx, executionCleanupTimeout)
	defer cancelDeadline()
	target := i.engine.Process(control.Target)
	// A restart repeats the request: the target keeps the termination it first got.
	err := target.Cancel(runExecutionContext(ctx, i.start), control)
	if err != nil && !errors.Is(err, scoperun.ErrProcessFinished) {
		return fmt.Errorf("execution: cancel waiting Interaction subtree: %w", err)
	}
	result, err := i.awaitExit(ctx, target)
	if err != nil {
		return fmt.Errorf("execution: join canceled Interaction subtree: %w", err)
	}
	if cause := result.Termination().Cause(); cause != scoperun.TerminationCauseHostCancellation {
		return fmt.Errorf("execution: waiting Interaction subtree %s finished with cause %s", control.Target, cause)
	}
	return nil
}

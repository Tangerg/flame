package execution

import (
	"context"
	"errors"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) reconcileUnknownEffectsGuarded() {
	defer i.reportExecutionDefect()
	i.reconcileUnknownEffects()
}

func (i *interactionSession) reconcileExecutionStateGuarded() {
	defer i.reportExecutionDefect()
	i.reconcileExecutionState()
}

func (i *interactionSession) stopReconciliation() {
	i.lifetime.stopReconciling()
	i.lifetime.reconcilers.Wait()
}

// The reconcilers read only committed tree state, the boundary and in-flight
// cancellations; every change to those wakes them, so they never poll.
func (i *interactionSession) reconcileUnknownEffects() {
	for !i.settleUnknownEffects() {
		select {
		case <-i.lifetime.unknownWake:
		case <-i.lifetime.reconciling.Done():
			return
		}
	}
}

func (i *interactionSession) reconcileExecutionState() {
	for {
		if i.publishWaitingBoundary() {
			continue
		}
		select {
		case <-i.lifetime.stateWake:
		case <-i.lifetime.reconciling.Done():
			return
		}
	}
}

// settleUnknownEffects stops the tree if it waits for an outcome nobody knows.
// It reports whether there is nothing left to watch.
func (i *interactionSession) settleUnknownEffects() bool {
	ctx := i.lifetime.reconciling
	stopped, err := i.stopUnresolvedTree(ctx)
	if err != nil && ctx.Err() == nil {
		i.reportProjectionFailure(err)
	}
	return stopped || err != nil || ctx.Err() != nil
}

// stopUnresolvedTree first asks the sources that keep receipts how their calls
// ended. No other call starts meanwhile.
func (i *interactionSession) stopUnresolvedTree(ctx context.Context) (bool, error) {
	if _, unresolved, err := i.unresolvedLoss(ctx); err != nil || !unresolved {
		return false, err
	}
	defer i.state.holdDispatch()()
	if err := i.investigateToolReceipts(ctx); err != nil {
		return false, err
	}
	loss, unresolved, err := i.unresolvedLoss(ctx)
	if err != nil || !unresolved {
		return false, err
	}
	err = i.engine.Process(i.rootID).Cancel(ctx, lossCancellation(i.rootID, loss))
	if errors.Is(err, scoperun.ErrProcessFinished) {
		err = nil
	}
	return true, err
}

func (i *interactionState) holdDispatch() func() {
	gate := make(chan struct{})
	i.mu.Lock()
	i.investigationGate = gate
	i.mu.Unlock()
	return func() {
		i.mu.Lock()
		defer i.mu.Unlock()
		close(gate)
		i.investigationGate = nil
	}
}

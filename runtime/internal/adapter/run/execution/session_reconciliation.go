package execution

import (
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
	for !i.reportUnknownEffects() {
		select {
		case <-i.lifetime.unknownWake:
		case <-i.lifetime.reconciling.Done():
			return
		}
	}
}

func (i *interactionSession) reconcileExecutionState() {
	for {
		progressed, err := i.reconcileCompletedDelegateChildren(i.lifetime.reconciling)
		if err != nil {
			i.reportProjectionFailure(err)
			return
		}
		if progressed || i.publishWaitingBoundary() {
			continue
		}
		select {
		case <-i.lifetime.stateWake:
		case <-i.lifetime.reconciling.Done():
			return
		}
	}
}

func (i *interactionSession) reportUnknownEffects() bool {
	ctx := i.lifetime.reconciling
	if ctx.Err() != nil {
		return true
	}
	ids, err := i.unknownEffectIDs(ctx)
	if err != nil {
		i.reportProjectionFailure(err)
		return true
	}
	if len(ids) == 0 {
		return false
	}
	resumeDispatch := i.state.holdReceiptInvestigation()
	if resumeDispatch == nil {
		return true
	}
	defer resumeDispatch()
	if _, err := i.investigateToolReceipts(ctx); err != nil {
		if ctx.Err() == nil {
			i.reportProjectionFailure(err)
		}
		return true
	}
	ids, err = i.unknownEffectIDs(ctx)
	if err != nil {
		if ctx.Err() == nil {
			i.reportProjectionFailure(err)
		}
		return true
	}
	if len(ids) == 0 {
		return false
	}
	i.state.mu.Lock()
	if i.state.unknownReported {
		i.state.mu.Unlock()
		return true
	}
	i.state.unknownReported = true
	process := i.state.process
	i.state.mu.Unlock()
	if err := process.Cancel(ctx, scoperun.Cancellation{Target: process.ID(), Reason: unresolvedEffectsStopReason, CorrelationID: unresolvedEffectsCorrelation}); err != nil && !errors.Is(err, scoperun.ErrProcessFinished) {
		i.reportProjectionFailure(err)
	}
	return true
}

func (i *interactionState) holdReceiptInvestigation() func() {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.unknownReported {
		return nil
	}
	if i.investigationGate != nil {
		return func() {}
	}
	gate := make(chan struct{})
	i.investigationGate = gate
	return func() {
		i.mu.Lock()
		defer i.mu.Unlock()
		close(gate)
		i.investigationGate = nil
	}
}

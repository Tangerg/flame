package runs

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/completion"
	"github.com/Tangerg/flame/sdk/go/identity"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/samber/lo"
)

type executionFactCommit struct {
	executorPayloadBase
	fact    ExecutionFact
	receipt *ExecutionFactReceipt
}

type ExecutionFactReceipt struct {
	done      chan struct{}
	admission CallAdmission
	err       error
}

// A committed start needs settlement even if a stop prevented dispatch.
type CallAdmission struct {
	runID    identity.RunID
	toolItem identity.ItemID
	stop     *Cancellation
}

func (a CallAdmission) ToolItem() identity.ItemID { return a.toolItem }

// A child can only be bound to the Tool Item the parent actually committed.
func (a CallAdmission) Child(memberID scoperun.ProcessID) MemberBinding {
	return MemberBinding{
		RunID: NewRunID(), MemberID: memberID, ParentRunID: a.runID, SpawnedByItemID: a.toolItem,
	}
}

// AwaitDispatch needs the call's own context. Scope cancels it when it
// withdraws the call, before the stop settles. Returning earlier would
// let a refused dispatch end the process as failed ahead of the stop.
func (a CallAdmission) AwaitDispatch(ctx context.Context) error {
	if a.stop == nil {
		return ctx.Err()
	}
	if err := a.stop.Wait(ctx); err != nil {
		return err
	}
	return ErrStopping
}

// NewExecutionFactEvent snapshots model and tool output for the observer.
// The producer may reuse its buffers before the receipt arrives.
func NewExecutionFactEvent(memberID scoperun.ProcessID, fact ExecutionFact) (ExecutorEvent, *ExecutionFactReceipt, error) {
	if lo.IsNil(fact) {
		return ExecutorEvent{}, nil, errors.New("runs: execution fact commit requires a fact")
	}
	owned, ok := cloneExecutionFact(fact)
	if !ok {
		return ExecutorEvent{}, nil, fmt.Errorf("runs: execution fact commit does not support %T", fact)
	}
	receipt := &ExecutionFactReceipt{done: make(chan struct{})}
	pending := executionFactCommit{fact: owned, receipt: receipt}
	return ExecutorEvent{MemberID: memberID, Payload: pending}, receipt, nil
}

func cloneExecutionFact(fact ExecutionFact) (ExecutionFact, bool) {
	switch value := fact.(type) {
	case ModelCallFailed, ToolCallStarted:
		return fact, true
	case ModelCallStarted:
		if value.Context != nil {
			value.Context = new(value.Context.Clone())
		}
		value.Inputs = slices.Clone(value.Inputs)
		for n := range value.Inputs {
			value.Inputs[n].Body = value.Inputs[n].Body.Clone()
		}
		return value, true
	case ModelCallCompleted:
		if value.Message != nil {
			value.Message = new(value.Message.Clone())
		}
		return value, true
	case ToolCallPrepared:
		value.Context = value.Context.Clone()
		return value, true
	case ExecutionTreeSettled:
		return value.clone()
	case ToolResultCommitted:
		return value.clone(), true
	case CompactionBoundary:
		value.Compaction = value.Compaction.Clone()
		return value, true
	case CompactionCompleted:
		value.Compaction = value.Compaction.Clone()
		return value, true
	default:
		return nil, false
	}
}

// Each event is consumed once by the segment pump, including a refusal
// after the segment has finished. Only that consumer can complete the write.
func (e executionFactCommit) complete(admission CallAdmission, err error) {
	e.receipt.admission = admission
	e.receipt.err = err
	close(e.receipt.done)
}

// Await returns the admission for a call start, or the zero value for other facts.
func (r *ExecutionFactReceipt) Await(ctx context.Context) (CallAdmission, error) {
	if r == nil || r.done == nil {
		return CallAdmission{}, errors.New("runs: malformed execution fact receipt")
	}
	if err := completion.Wait(ctx, r.done); err != nil {
		return CallAdmission{}, err
	}
	return r.admission, r.err
}

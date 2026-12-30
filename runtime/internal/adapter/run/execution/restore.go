package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) bindContinuationTree(ctx context.Context, continuation runs.ExecutionContinuation, checkpoint interactionCheckpointState, accepted bool) error {
	inspection := checkpoint.tree.inspection
	snapshots := make(map[scoperun.ProcessID]scoperun.ProcessInspection, len(inspection.Processes))
	for _, snapshot := range inspection.Processes {
		snapshots[snapshot.ID] = snapshot
		if len(unresolvedEffects(snapshot)) > 0 {
			return fmt.Errorf("%w: waiting tree contains unresolved effects", runs.ErrExecutorStateLost)
		}
	}
	if err := i.restorable(ctx, checkpoint.tree.segment); err != nil {
		return err
	}
	members, err := checkpoint.handoff.survivors(continuation)
	if err != nil {
		return err
	}
	bindings, err := i.restoreBindings(checkpoint.history, snapshots, members)
	if err != nil {
		return fmt.Errorf("%w: waiting delegate bindings: %w", runs.ErrExecutorStateLost, err)
	}
	if accepted {
		if err := acceptedReleaseBoundary(checkpoint.handoff, inspection, checkpoint.handoff.retired(members)); err != nil {
			return err
		}
	}
	// Recover commits activation without replaying admission. Its first Store
	// callback must see precisely the bindings checked against this tree.
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	if i.state.phase != interactionPending || i.state.process != nil {
		return runs.ErrExecutionClaimed
	}
	i.state.bindings = bindings
	i.state.waitingCheckpoint = continuation.Checkpoint.Clone()
	return nil
}

func (i *interactionSession) stageRecovery(checkpoint interactionCheckpointState, boundary interactionBoundary) {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	i.latestChange.Store(&treeChange{after: checkpoint.tree})
	i.state.restoreHead = checkpoint.tree.head
	i.state.pendingInputs = checkpoint.pendingInputs
	i.state.toolMetadata = make(map[string]toolCallMetadata, len(checkpoint.recoverableCalls))
	for id, capture := range checkpoint.recoverableCalls {
		i.state.toolMetadata[id] = toolCallMetadata{toolCallCapture: capture}
	}
	if boundary == interactionBoundaryWaiting {
		i.state.phase = interactionBegun
	}
	i.state.holdBoundary(boundary)
}

func (i *interactionSession) recoverTree() error {
	process, err := i.engine.Recover(runExecutionContext(i.lifetime.execution, i.start), i.deployment, i.rootID)
	if err != nil {
		return fmt.Errorf("execution: recover acknowledged interaction tree: %w", err)
	}
	i.state.mu.Lock()
	i.state.process = process
	i.state.restoreHead = runs.ExecutionTreeHead{}
	i.state.mu.Unlock()
	return nil
}

func (i *interactionSession) recoverInputHandoff(ctx context.Context) error {
	if err := i.recoverTree(); err != nil {
		return err
	}
	loss, unresolved, err := i.unresolvedLoss(ctx)
	if err != nil {
		return fmt.Errorf("execution: inspect restored interaction tree: %w", err)
	}
	if unresolved {
		return fmt.Errorf("%w: restored interaction has unresolved effects: %s", runs.ErrExecutorStateLost, loss.Detail)
	}
	return nil
}

func (i *interactionSession) restoreBindings(
	history scoperun.Log,
	snapshots map[scoperun.ProcessID]scoperun.ProcessInspection,
	members map[scoperun.ProcessID]runs.ExecutionMember,
) (runBindings, error) {
	deployments, err := i.state.boundDeployments()
	if err != nil {
		return runBindings{}, err
	}
	for id, process := range snapshots {
		_, survives := members[id]
		active := !process.Status.Terminal() && !deployments.interactionChild(process.Program)
		if active != survives {
			return runBindings{}, fmt.Errorf("process %s disagrees with the surviving members", id)
		}
	}
	projected, err := interaction.ProjectHistory(history, deployments.interactionRefs()...)
	if err != nil {
		return runBindings{}, err
	}
	bindings := newRunBindings(history.Root, members[history.Root].RunID)
	for _, attribution := range projected.DelegateAttributions() {
		parentID, _ := attribution.ProcessID().Parent()
		parent, parentHeld := snapshots[parentID]
		child, childHeld := snapshots[attribution.ProcessID()]
		if !parentHeld || !childHeld {
			continue
		}
		if err := bindings.restoreDelegate(deployments, members, parent, child, attribution); err != nil {
			return runBindings{}, fmt.Errorf("delegate child %s: %w", child.ID, err)
		}
	}
	for processID := range members {
		if bindings.members[processID].IsZero() {
			return runBindings{}, fmt.Errorf("surviving member %s has no delegate attribution", processID)
		}
	}
	return bindings, nil
}

// The surviving parent's drained tools say which answers are still owed
// even when the child has already ended.
func (b runBindings) restoreDelegate(
	deployments *interactionDeploymentSet,
	members map[scoperun.ProcessID]runs.ExecutionMember,
	parent, child scoperun.ProcessInspection,
	attribution interaction.DelegateAttribution,
) error {
	member, survives := members[child.ID]
	if survives {
		b.members[child.ID] = member.RunID
	}
	call := attribution.ToolCall()
	target, managed := deployments.delegateTarget(parent.Program, call.Name)
	if !managed || target.Ref() != child.Program {
		return errors.New("changed exact deployment")
	}
	arguments, err := decodeDelegateCall(call, target.Descriptor())
	if err != nil {
		return fmt.Errorf("decode delegate input: %w", err)
	}
	pending, err := newDelegateCall(child.ID, attribution.ModelCallSequence(), attribution.ToolCallIndex(), call, arguments)
	if err != nil {
		return err
	}
	owner := interactionMember(parent.ID)
	for _, drained := range members[owner].DrainedTools {
		if drained.CallID != pending.start.CallID {
			continue
		}
		if drained.SourceCallID != call.ID {
			return errors.New("child differs from its unfinished parent tool")
		}
		b.calls[child.ID] = pending
		return nil
	}
	if survives {
		return errors.New("no unfinished parent tool")
	}
	return nil
}

// restorable reports whether the checkpointed tree restores against the
// current program without fencing the writer that holds it.
func (i *interactionSession) restorable(ctx context.Context, segment scoperun.Log) error {
	err := i.engine.VerifyRecovery(ctx, i.deployment, segment)
	if errors.Is(err, scoperun.ErrInvalidLog) || errors.Is(err, scoperun.ErrInvalidProgram) {
		return fmt.Errorf("%w: %w", runs.ErrExecutorStateLost, err)
	}
	return err
}

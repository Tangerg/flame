package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

func (i *InteractionExecutor) StageUncertainExecution(ctx context.Context, active runs.ActiveExecution) (runs.UncertainRecovery, error) {
	if active.Run.SessionID() != active.Session.ID() {
		return nil, errors.New("execution: recovery Run belongs to a different Session")
	}
	if active.Run.State() != run.Running || !active.Run.Lineage().IsRoot() {
		return runs.RecoveryUnavailable{}, nil
	}
	plan, available, err := i.planUncertainRecovery(ctx, active)
	if err != nil {
		return nil, err
	}
	if !available {
		return runs.RecoveryUnavailable{}, nil
	}
	return i.stageUncertainRecovery(ctx, plan)
}

type uncertainRecoveryPlan struct {
	checkpoint   interactionCheckpointState
	proofs       map[scoperun.EffectID]toolCallCapture
	tools        []runs.RecoveredTool
	ref          runs.ExecutorRef
	continuation runs.ExecutionContinuation
}

func (i *InteractionExecutor) planUncertainRecovery(ctx context.Context, active runs.ActiveExecution) (uncertainRecoveryPlan, bool, error) {
	root := active.Run
	retained, checkpoint, available, err := i.loadRetainedRootCheckpoint(ctx, root)
	if err != nil || !available {
		return uncertainRecoveryPlan{}, false, err
	}
	proofs, err := checkpoint.recoverableReceipts()
	if err != nil || len(proofs) == 0 {
		return uncertainRecoveryPlan{}, false, err
	}
	tools, receipted, err := recoverSegmentTools(active, checkpoint)
	if err != nil || !receipted {
		return uncertainRecoveryPlan{}, false, err
	}
	ref := newExecutorRef(root.SessionID())
	continuation, err := runs.NewExecutionContinuation(runs.ExecutionContinuation{
		Session: active.Session, ExecutorID: ref.ExecutorID, RootRunID: root.ID(),
		Checkpoint: retained, Capabilities: root.Capabilities(), GoalIncarnationID: root.GoalIncarnationID(),
		Members: []runs.ExecutionMember{{RunID: root.ID(), MemberID: checkpoint.tree.head.RootID, ModelSelection: root.ModelSelection()}},
	})
	if err != nil {
		return uncertainRecoveryPlan{}, false, err
	}
	if err := validateRestoreWorkspace(continuation); err != nil {
		if errors.Is(err, runs.ErrExecutorStateLost) {
			return uncertainRecoveryPlan{}, false, nil
		}
		return uncertainRecoveryPlan{}, false, err
	}
	available, err = i.originalSourcesAvailable(ctx, checkpoint, proofs)
	if err != nil || !available {
		return uncertainRecoveryPlan{}, false, err
	}
	return uncertainRecoveryPlan{
		checkpoint: checkpoint, proofs: proofs,
		tools: tools, ref: ref, continuation: continuation,
	}, true, nil
}

func (i *InteractionExecutor) loadRetainedRootCheckpoint(ctx context.Context, root run.Run) (runs.ExecutorCheckpoint, interactionCheckpointState, bool, error) {
	start := interactionStartID(root.SessionID(), root.ID())
	if !start.Valid() {
		return runs.ExecutorCheckpoint{}, interactionCheckpointState{}, false, scoperun.ErrInvalidStartID
	}
	rootID := start.Root()
	retained, err := i.config.ExecutionTrees.LoadCheckpoint(ctx, rootID.String())
	if errors.Is(err, runs.ErrExecutorCheckpointNotFound) {
		return runs.ExecutorCheckpoint{}, interactionCheckpointState{}, false, nil
	}
	if err != nil || !i.acceptsBuild(retained.BuildID) {
		return runs.ExecutorCheckpoint{}, interactionCheckpointState{}, false, err
	}
	checkpoint, err := decodeRunCheckpoint(retained, root.SessionID(), root.ID())
	if err != nil {
		return runs.ExecutorCheckpoint{}, interactionCheckpointState{}, false, err
	}
	head, found, err := i.config.ExecutionTrees.LoadExecutionTree(ctx, root.SessionID(), rootID.String())
	if err != nil {
		return runs.ExecutorCheckpoint{}, interactionCheckpointState{}, false, err
	}
	if !found {
		return runs.ExecutorCheckpoint{}, interactionCheckpointState{}, false, errors.New("execution: retained context has no acknowledged tree")
	}
	checkpoint.tree, err = readExecutionTree(ctx, i.config.ExecutionTrees, head, rootID)
	if err != nil {
		return runs.ExecutorCheckpoint{}, interactionCheckpointState{}, false, err
	}
	return retained, checkpoint, true, nil
}

func (i *InteractionExecutor) stageUncertainRecovery(ctx context.Context, plan uncertainRecoveryPlan) (_ runs.UncertainRecovery, resultErr error) {
	finish, err := i.sessions.beginAssembly()
	if err != nil {
		return nil, err
	}
	defer finish()
	checkpoint := plan.checkpoint
	session, err := i.assembleInteraction(ctx, plan.ref, checkpoint.restoredStart(plan.continuation), &checkpoint)
	if errors.Is(err, runs.ErrOriginalSourcePending) {
		return runs.RecoveryDeferred{}, nil
	}
	if errors.Is(err, runs.ErrExecutorStateLost) {
		return runs.RecoveryUnavailable{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() {
		if session != nil {
			resultErr = errors.Join(resultErr, i.discardInteraction(session))
		}
	}()
	if err := session.restorable(ctx, checkpoint.tree.segment); err != nil {
		if errors.Is(err, runs.ErrExecutorStateLost) {
			return runs.RecoveryUnavailable{}, nil
		}
		return nil, err
	}
	if err := session.verifySettledTools(ctx, plan.proofs, plan.tools); err != nil {
		return nil, err
	}
	if err := session.validateCapturedTools(checkpoint.tree.inspection, plan.proofs); err != nil {
		return nil, err
	}
	session.stageRecovery(checkpoint, interactionBoundaryRecovery)
	if err := i.publishInteraction(ctx, session); err != nil {
		return nil, err
	}
	session = nil
	return runs.StagedRecovery{Ref: plan.ref, MemberID: checkpoint.tree.head.RootID, Tools: plan.tools}, nil
}

func recoverSegmentTools(active runs.ActiveExecution, checkpoint interactionCheckpointState) ([]runs.RecoveredTool, bool, error) {
	var tools []runs.RecoveredTool
	for _, invocation := range active.Tools {
		if invocation.RunID != active.Run.ID() || invocation.SegmentID != active.Run.ActiveSegmentID() {
			continue
		}
		metadata, found := checkpoint.toolMetadata[invocation.CallID]
		if !found || metadata.Receipt == nil {
			return nil, false, nil
		}
		item, found := active.Items[invocation.ItemID]
		if !found || item.RunID() != active.Run.ID() || item.SessionID() != active.Run.SessionID() || item.Status() != transcript.ItemRunning {
			return nil, false, errors.New("execution: captured Tool Item is unavailable")
		}
		original, found := item.ToolCall()
		if !found || !original.Invocation.MatchesSource(metadata.Start.ToolName, metadata.Start.Source, metadata.Start.SourceFingerprint) {
			return nil, false, errors.New("execution: captured Tool attribution differs from the original Item")
		}
		tools = append(tools, runs.RecoveredTool{Start: metadata.Start, Invocation: invocation})
	}
	return tools, true, nil
}

func (i *InteractionExecutor) BeginUncertainExecution(ctx context.Context, ref runs.ExecutorRef) error {
	session, err := i.session(ref)
	if err != nil {
		return err
	}
	if err := session.state.begin(interactionBoundaryRecovery); err != nil {
		return err
	}
	if err := session.recoverTree(); err != nil {
		return err
	}
	session.reportUnknownEffects()
	session.state.mu.Lock()
	session.state.continueExecution()
	session.state.mu.Unlock()
	session.startWorkers()
	return nil
}

func (i interactionCheckpointState) recoverableReceipts() (map[scoperun.EffectID]toolCallCapture, error) {
	inspection := i.tree.inspection
	rootID := inspection.Root
	proofs := make(map[scoperun.EffectID]toolCallCapture)
	for _, metadata := range i.toolMetadata {
		if metadata.Receipt == nil {
			continue
		}
		if metadata.MemberID != rootID.String() {
			return nil, nil
		}
		id := metadata.Receipt.EffectID
		if _, duplicate := proofs[id]; duplicate {
			return nil, errors.New("execution: duplicate retained Tool effect identity")
		}
		proofs[id] = metadata.toolCallCapture
	}
	if len(proofs) == 0 {
		return nil, nil
	}
	if !receiptsBoundRecovery(inspection, rootID, proofs) {
		return nil, nil
	}
	return proofs, nil
}

func receiptsBoundRecovery(inspection scoperun.TreeInspection, rootID scoperun.ProcessID, proofs map[scoperun.EffectID]toolCallCapture) bool {
	root, found := inspection.Process(rootID)
	if !found || (root.Status != scoperun.StatusRunning && root.Status != scoperun.StatusWaiting && root.Status != scoperun.StatusDraining) {
		return false
	}
	for _, process := range inspection.Processes {
		if len(process.Waits) > 0 {
			return false
		}
		for _, pending := range process.PendingEffects {
			if pending.Outcome.Valid() && pending.Outcome.Status() != scoperun.SettlementStatusUnknown {
				continue
			}
			if _, supported := proofs[pending.Request.ID()]; !supported {
				return false
			}
		}
	}
	return true
}

func (i *interactionSession) verifySettledTools(ctx context.Context, proofs map[scoperun.EffectID]toolCallCapture, open []runs.RecoveredTool) error {
	attempts := make(map[string]struct{}, len(open))
	for _, call := range open {
		attempts[call.Invocation.CallID] = struct{}{}
	}
	for _, metadata := range proofs {
		callID := metadata.Start.CallID
		if _, attempted := attempts[callID]; attempted {
			continue
		}
		_, published, err := i.executionTrees.PublishedResult(ctx, i.scope.SessionID, callID)
		if err != nil {
			return err
		}
		if !published {
			return errors.New("execution: captured Tool has neither its original attempt nor a published result")
		}
	}
	return nil
}

func (i *InteractionExecutor) originalSourcesAvailable(ctx context.Context, checkpoint interactionCheckpointState, proofs map[scoperun.EffectID]toolCallCapture) (bool, error) {
	for id, metadata := range proofs {
		proof := metadata.Receipt
		if _, found := checkpoint.tree.inspection.Process(id.Process); !found {
			return false, errors.New("execution: retained Tool process is missing")
		}
		activation, err := originalToolActivation(metadata.Start.Source, proof.Release, checkpoint.bindings)
		if err != nil {
			return false, err
		}
		available, err := i.config.OriginalToolResults.AwaitOriginalToolSource(ctx, metadata.Start.Source, proof.Release, proof.Authority, activation)
		if err != nil {
			return false, err
		}
		if !available {
			return false, nil
		}
	}
	return true, nil
}

// validateCapturedTools checks each retained Tool against the compiled Program:
// its request must still execute the captured proposal, and its effective
// arguments must still satisfy the Tool's contract.
func (i *interactionSession) validateCapturedTools(inspection scoperun.TreeInspection, proofs map[scoperun.EffectID]toolCallCapture) error {
	for id, metadata := range proofs {
		process, found := inspection.Process(id.Process)
		if !found {
			return errors.New("execution: retained Tool process is missing")
		}
		for _, pending := range process.PendingEffects {
			if pending.Request.ID() != id {
				continue
			}
			invocation, err := interaction.ToolInvocationFromRequest(pending.Request)
			if err != nil {
				return err
			}
			identity, err := toolInvocationID(invocation)
			if err != nil {
				return err
			}
			if invocation.Reference().Process != inspection.Root || identity.String() != metadata.Start.CallID {
				return errors.New("execution: retained request differs from its captured attribution")
			}
		}
		owner := i.state.deployments.observedTools[process.Program][metadata.Start.Source]
		if !owner.matchesReceipt(*metadata.Receipt) {
			return errors.New("execution: captured Tool owner is unavailable")
		}
		if _, err := owner.binding.Contract().Prepare(toolcontract.Request{Name: metadata.Start.ToolName, Arguments: metadata.Start.Input.Arguments().Canonical()}, toolcontract.Admission{}); err != nil {
			return fmt.Errorf("execution: validate captured effective arguments: %w", err)
		}
	}
	return nil
}

package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	scoperun "github.com/Tangerg/scope/agent/run"
)

type executionMember struct {
	run.TreeMember
	drainedTools []runs.DrainedTool
}

type continuationTree struct {
	continuation runs.ExecutionContinuation
	checkpoint   interactionCheckpointState
	members      map[scoperun.ProcessID]executionMember
}

func (c interactionCheckpointState) continuationTree(continuation runs.ExecutionContinuation, subtree *subtreeCancellationRestore) (continuationTree, error) {
	members := make(map[scoperun.ProcessID]executionMember)
	for member, value := range continuation.Members() {
		members[member.MemberID] = executionMember{TreeMember: value.TreeMember(), drainedTools: member.DrainedTools}
	}
	if subtree != nil {
		if err := subtree.bindMembers(members, c); err != nil {
			return continuationTree{}, err
		}
	}
	if err := c.handoff.checkMembers(members, continuation.Root()); err != nil {
		return continuationTree{}, err
	}
	return continuationTree{continuation: continuation, checkpoint: c, members: members}, nil
}

func (i *InteractionExecutor) restoreSubtree(
	ctx context.Context,
	continuation runs.ExecutionContinuation,
	boundary interactionBoundary,
	subtree *subtreeCancellationRestore,
) (*interactionSession, error) {
	if err := validateRestoreWorkspace(continuation.Session); err != nil {
		return nil, err
	}
	checkpoint, err := i.loadCheckpointTree(ctx, continuation, nil)
	if err != nil {
		return nil, err
	}
	if boundary == interactionBoundaryWaiting {
		if err := requireWaitingBoundary(checkpoint); err != nil {
			return nil, err
		}
	}
	tree, err := checkpoint.continuationTree(continuation, subtree)
	if err != nil {
		return nil, err
	}
	return i.restoreContinuationTree(ctx, tree, boundary, subtree)
}

func (i *InteractionExecutor) restoreContinuationTree(
	ctx context.Context,
	tree continuationTree,
	boundary interactionBoundary,
	subtree *subtreeCancellationRestore,
) (_ *interactionSession, err error) {
	finishAssembly, err := i.sessions.beginAssembly()
	if err != nil {
		return nil, err
	}
	defer finishAssembly()
	continuation, checkpoint := tree.continuation, tree.checkpoint
	start := checkpoint.restoredStart(continuation.Session, continuation.Root())
	session, err := i.restoreInteraction(ctx, continuation.ExecutorRef(), start, &checkpoint)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, i.discardInteraction(session))
		}
	}()
	if err := session.bindContinuationTree(ctx, tree); err != nil {
		return nil, fmt.Errorf("execution: validate continuation tree: %w", err)
	}
	session.stageRecovery(checkpoint, boundary)
	if err := i.publishRestored(ctx, session, checkpoint, boundary, subtree); err != nil {
		return nil, restorationError(err)
	}
	return session, nil
}

func (i *InteractionExecutor) publishRestored(
	ctx context.Context,
	session *interactionSession,
	checkpoint interactionCheckpointState,
	boundary interactionBoundary,
	subtree *subtreeCancellationRestore,
) error {
	if subtree != nil {
		session.state.mu.Lock()
		session.state.bindings.retireSubtree(subtree.control.Target)
		session.state.mu.Unlock()
		return i.publishInteraction(ctx, session)
	}
	if boundary == interactionBoundaryAccepted {
		// A partially released tree can drive Scope immediately on Recover.
		// Begin must attach the product observer before taking its writer.
		return i.publishInteraction(ctx, session)
	}
	return i.publishWaitingInteraction(ctx, session, checkpoint)
}

func (i *InteractionExecutor) loadCheckpointTree(ctx context.Context, continuation runs.ExecutionContinuation, live *interactionSession) (interactionCheckpointState, error) {
	checkpoint, err := decodeRunCheckpoint(continuation.Checkpoint, continuation.Session.ID(), continuation.Root().ID())
	if err != nil {
		return interactionCheckpointState{}, fmt.Errorf("%w: parse interaction checkpoint: %w", runs.ErrExecutorStateLost, err)
	}
	rootID := checkpoint.handoff.rootID
	head, found, err := i.config.ExecutionTrees.LoadExecutionTree(ctx, continuation.Root().ID())
	if err != nil {
		return interactionCheckpointState{}, err
	}
	if !found {
		return interactionCheckpointState{}, fmt.Errorf("%w: execution tree head is missing", runs.ErrExecutorStateLost)
	}
	if live != nil {
		checkpoint.tree, err = live.treeAt(ctx, head, rootID)
	} else {
		checkpoint.history, err = readExecutionHistory(ctx, i.config.ExecutionTrees, head, rootID)
		if err == nil {
			checkpoint.tree, err = newExecutionTree(head, checkpoint.history)
		}
	}
	if err != nil {
		return interactionCheckpointState{}, fmt.Errorf("%w: %w", runs.ErrExecutorStateLost, err)
	}
	return checkpoint, nil
}

func requireWaitingBoundary(checkpoint interactionCheckpointState) error {
	inspection := checkpoint.tree.inspection
	if root, found := inspection.Process(checkpoint.handoff.rootID); !found || !isInteractionWaitingBoundary(root.Status) {
		return fmt.Errorf("%w: interaction restore requires a product waiting boundary", runs.ErrExecutorStateLost)
	}
	return nil
}

func (i *InteractionExecutor) publishWaitingInteraction(ctx context.Context, session *interactionSession, checkpoint interactionCheckpointState) error {
	if err := session.recoverInputHandoff(ctx); err != nil {
		return err
	}
	interruptions, err := session.memberInterruptions(checkpoint.tree.inspection)
	if err != nil {
		return fmt.Errorf("%w: inspect restored interaction input: %w", runs.ErrExecutorStateLost, err)
	}
	if len(interruptions) == 0 {
		return fmt.Errorf("%w: restored interaction tree has no pending input", runs.ErrExecutorStateLost)
	}
	if err := i.publishInteraction(ctx, session); err != nil {
		return err
	}
	session.startWorkers()
	return nil
}

func validateRestoreWorkspace(sess session.Session) error {
	if sess.Isolated() {
		return fmt.Errorf("%w: isolated workspaces are not restorable after executor loss", runs.ErrExecutorStateLost)
	}
	bound := sess.Workspace()
	if err := directoryid.Verify(bound); err != nil {
		if errors.Is(err, directoryid.ErrChanged) {
			return fmt.Errorf("%w: restore workspace %q: %w", runs.ErrExecutorStateLost, bound.Path(), err)
		}
		return fmt.Errorf("execution: inspect restore workspace %q: %w", bound.Path(), err)
	}
	return nil
}

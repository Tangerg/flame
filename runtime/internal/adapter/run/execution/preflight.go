package execution

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *InteractionExecutor) StageContinuation(ctx context.Context, request runs.ContinuationRequest) (runs.StagedContinuation, error) {
	plan, err := i.planContinuation(ctx, request)
	if err != nil {
		return runs.StagedContinuation{}, err
	}
	for _, answer := range plan.answers {
		if !answer.pending {
			return runs.StagedContinuation{}, fmt.Errorf("%w: new answer has no current wait", runs.ErrExecutorStateLost)
		}
	}
	if plan.live != nil {
		start := plan.live.continueWith(plan.answers, request.Input)
		start.Borrowed = true
		return start, nil
	}
	return i.stageRestoredContinuation(ctx, plan, request.Input)
}

func (i *InteractionExecutor) StageAcceptedContinuation(ctx context.Context, request runs.ContinuationRequest) (runs.StagedContinuation, error) {
	plan, err := i.planContinuation(ctx, request)
	if err != nil {
		return runs.StagedContinuation{}, err
	}
	if plan.live != nil {
		return plan.live.continueWith(plan.answers, request.Input), nil
	}
	if err := i.admitRecovery(ctx, plan.tree.checkpoint.plugins, request.Execution.Root().ModelSelection); err != nil {
		return runs.StagedContinuation{}, err
	}
	return i.stageRestoredContinuation(ctx, plan, request.Input)
}

type continuationPlan struct {
	live    *interactionSession
	tree    continuationTree
	answers []continuationAnswer
}

func (i *InteractionExecutor) planContinuation(ctx context.Context, request runs.ContinuationRequest) (continuationPlan, error) {
	if err := ctx.Err(); err != nil {
		return continuationPlan{}, err
	}
	continuation := request.Execution
	if !i.acceptsBuild(continuation.Checkpoint.BuildID) {
		return continuationPlan{}, fmt.Errorf("%w: continuation belongs to another build", runs.ErrExecutorStateLost)
	}
	live, err := i.sessions.lookup(continuation.ExecutorRef())
	if err != nil {
		return continuationPlan{}, err
	}
	if live != nil {
		live.state.mu.Lock()
		err = live.requireWaiting(continuation.Checkpoint)
		live.state.mu.Unlock()
		if err != nil {
			return continuationPlan{}, err
		}
	} else if err := validateRestoreWorkspace(continuation); err != nil {
		return continuationPlan{}, err
	}
	checkpoint, err := i.loadCheckpointTree(ctx, continuation, live)
	if err != nil {
		return continuationPlan{}, err
	}
	tree, err := checkpoint.continuationTree(continuation)
	if err != nil {
		return continuationPlan{}, err
	}
	answers, err := tree.planAnswers(request.Answers)
	if err != nil {
		return continuationPlan{}, err
	}
	return continuationPlan{live: live, tree: tree, answers: answers}, nil
}

func (i *InteractionExecutor) stageRestoredContinuation(ctx context.Context, plan continuationPlan, input *runs.ResumeInput) (runs.StagedContinuation, error) {
	session, err := i.restoreContinuationTree(ctx, plan.tree, interactionBoundaryAccepted, nil)
	if err != nil {
		return runs.StagedContinuation{}, err
	}
	return session.continueWith(plan.answers, input), nil
}

// Keep the prepared payloads for activation without retaining the replay log.
func (i *interactionSession) continueWith(answers []continuationAnswer, input *runs.ResumeInput) runs.StagedContinuation {
	return runs.StagedContinuation{Ref: i.ref, Begin: func(ctx context.Context) error {
		return i.releaseAnswers(ctx, answers, input)
	}}
}

func (cut interactionHandoff) survivors(continuation runs.ExecutionContinuation) (map[scoperun.ProcessID]runs.ExecutionMember, error) {
	survivors := make(map[scoperun.ProcessID]runs.ExecutionMember, len(continuation.Members))
	for _, member := range continuation.Members {
		id := member.MemberID
		captured := cut.progress[id]
		if captured.Status != scoperun.StatusPaused || !captured.Member {
			return nil, fmt.Errorf("%w: continuation member has no captured paused owner", runs.ErrExecutorStateLost)
		}
		survivors[id] = member
	}
	if survivors[cut.rootID].RunID != continuation.Root().RunID {
		return nil, fmt.Errorf("%w: root lineage changed", runs.ErrExecutorStateLost)
	}
	for id, member := range survivors {
		if id == cut.rootID {
			continue
		}
		parent, _ := id.Parent()
		owner, found := cut.progress.member(parent)
		if !found || survivors[owner].RunID != member.Lineage.ParentRunID() {
			return nil, fmt.Errorf("%w: child lineage changed", runs.ErrExecutorStateLost)
		}
	}
	return survivors, nil
}

package execution

import (
	"context"
	"errors"
	"fmt"

	runinput "github.com/Tangerg/flame/runtime/internal/adapter/run/input"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *InteractionExecutor) PrepareContinuation(ctx context.Context, continuation runs.ExecutionContinuation, answers []runs.InterruptAnswer) ([]approval.RememberRequest, error) {
	release, err := i.checkContinuation(ctx, continuation, answers)
	if err != nil {
		return nil, err
	}
	var requests []approval.RememberRequest
	for _, planned := range release.answers {
		if !planned.wait.Valid() {
			return nil, fmt.Errorf("%w: new answer has no current wait", runs.ErrExecutorStateLost)
		}
		verdict := planned.answer.Resolution.Approval()
		if verdict == nil || verdict.RememberScope() == "" {
			continue
		}
		request, err := i.rememberedApprovalRequest(continuation, planned, *verdict)
		if err != nil {
			return nil, err
		}
		requests = append(requests, request)
	}
	return requests, nil
}

func (i *InteractionExecutor) ValidateAcceptedContinuation(ctx context.Context, continuation runs.ExecutionContinuation, answers []runs.InterruptAnswer) error {
	_, err := i.checkContinuation(ctx, continuation, answers)
	return err
}

func (i *InteractionExecutor) checkContinuation(ctx context.Context, continuation runs.ExecutionContinuation, answers []runs.InterruptAnswer) (continuationRelease, error) {
	if err := ctx.Err(); err != nil {
		return continuationRelease{}, err
	}
	if err := continuation.Validate(); err != nil {
		return continuationRelease{}, err
	}
	if !i.acceptsBuild(continuation.Checkpoint.BuildID) {
		return continuationRelease{}, fmt.Errorf("%w: continuation belongs to another build", runs.ErrExecutorStateLost)
	}
	ref := runs.ExecutorRef{SessionID: continuation.Session.ID(), ExecutorID: continuation.ExecutorID}
	if _, err := i.session(ref); errors.Is(err, runs.ErrExecutorNotLive) {
		if err := validateRestoreWorkspace(continuation); err != nil {
			return continuationRelease{}, err
		}
	} else if err != nil {
		return continuationRelease{}, err
	}
	checkpoint, err := i.loadCheckpointTree(ctx, continuation)
	if err != nil {
		return continuationRelease{}, err
	}
	tree := checkpoint.tree
	retired, err := continuationRetiredProcesses(checkpoint.handoff, tree, continuation.Members)
	if err != nil {
		return continuationRelease{}, err
	}
	inspection, err := tree.Inspect()
	if err != nil {
		return continuationRelease{}, err
	}
	return planContinuationRelease(checkpoint.handoff, inspection, retired, answers)
}

func (i *InteractionExecutor) rememberedApprovalRequest(continuation runs.ExecutionContinuation, planned continuationAnswer, verdict approval.Resolution) (approval.RememberRequest, error) {
	prompt, err := runinput.DecodePrompt(planned.wait.Question.JSON())
	if err != nil {
		return approval.RememberRequest{}, err
	}
	waiting, ok := prompt.(runs.ApprovalPrompt)
	review := planned.answer.Approval
	if !ok || review == nil || waiting.Review() != *review {
		return approval.RememberRequest{}, fmt.Errorf("%w: remembered invocation authority differs from its wait", runs.ErrExecutorStateLost)
	}
	schema := planned.target.approvalInputSchema
	if !schema.Valid() {
		return approval.RememberRequest{}, fmt.Errorf("%w: approval input schema is missing", runs.ErrExecutorStateLost)
	}
	arguments := verdict.EffectiveArguments(waiting.Arguments)
	if err := schema.Validate([]byte(arguments.Canonical())); err != nil {
		return approval.RememberRequest{}, fmt.Errorf("%w: remembered invocation does not satisfy its Tool schema: %w", runs.ErrInvalidInterruptResponse, err)
	}
	subject, err := i.config.ToolInterpreter.ApprovalSubject(waiting.Tool, arguments)
	if err != nil {
		if errors.Is(err, tool.ErrInvalidArguments) {
			return approval.RememberRequest{}, fmt.Errorf("%w: remembered invocation arguments: %w", runs.ErrInvalidInterruptResponse, err)
		}
		return approval.RememberRequest{}, fmt.Errorf("execution: derive remembered Tool approval subject: %w", err)
	}
	return approval.RememberRequest{
		Scope: verdict.RememberScope(), Decision: verdict.Decision(),
		SessionID: continuation.Session.ID(), WorkspaceDir: continuation.Session.Workspace().Path(),
		Tool: waiting.Tool, SourceFingerprint: waiting.SourceFingerprint, Subject: approval.InvocationSubject(subject),
	}, nil
}

func continuationRetiredProcesses(cut interactionHandoff, head scoperun.Log, members []runs.ExecutionMember) (map[scoperun.ProcessID]bool, error) {
	survivors, err := continuationSurvivors(cut, members)
	if err != nil {
		return nil, err
	}
	retiredRoots := make(map[scoperun.ProcessID]bool)
	for id, progress := range cut.progress {
		if progress.OwnerID == id.String() && id != cut.rootID {
			_, survives := survivors[id]
			retiredRoots[id] = !survives
		}
	}
	return retiredHandoffProcesses(cut, head, retiredRoots), nil
}

func continuationSurvivors(cut interactionHandoff, members []runs.ExecutionMember) (map[scoperun.ProcessID]runs.ExecutionMember, error) {
	survivors := make(map[scoperun.ProcessID]runs.ExecutionMember)
	for _, member := range members {
		id, err := scoperun.ParseProcessID(member.MemberID)
		if err != nil {
			return nil, err
		}
		captured := cut.progress[id]
		if captured.Status != scoperun.StatusPaused || captured.OwnerID != member.MemberID {
			return nil, fmt.Errorf("%w: continuation member has no captured paused owner", runs.ErrExecutorStateLost)
		}
		survivors[id] = member
	}
	for id, member := range survivors {
		parent, child := id.Parent()
		if id == cut.rootID {
			if child || !member.ParentRunID.IsZero() {
				return nil, fmt.Errorf("%w: root lineage changed", runs.ErrExecutorStateLost)
			}
			continue
		}
		for child && cut.progress[parent].OwnerID != parent.String() {
			parent, child = parent.Parent()
		}
		if !child || survivors[parent].RunID != member.ParentRunID {
			return nil, fmt.Errorf("%w: child lineage changed", runs.ErrExecutorStateLost)
		}
	}
	return survivors, nil
}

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

func (i *InteractionExecutor) PrepareContinuation(ctx context.Context, continuation runs.ExecutionContinuation, answers []runs.InterruptAnswer, candidates []runs.RememberedRuleCandidate) ([]approval.RememberRequest, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := continuation.Validate(); err != nil {
		return nil, err
	}
	if !i.acceptsBuild(continuation.Checkpoint.BuildID) {
		return nil, fmt.Errorf("%w: continuation belongs to another build", runs.ErrExecutorStateLost)
	}
	ref := runs.ExecutorRef{SessionID: continuation.Session.ID(), ExecutorID: continuation.ExecutorID}
	if _, err := i.session(ref); errors.Is(err, runs.ErrExecutorNotLive) {
		if err := validateRestoreWorkspace(continuation); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	checkpoint, err := i.loadCheckpointTree(ctx, continuation)
	if err != nil {
		return nil, err
	}
	tree := checkpoint.tree
	retired, err := continuationRetiredProcesses(checkpoint.handoff, tree, continuation.Members)
	if err != nil {
		return nil, err
	}
	inspection, err := tree.Inspect()
	if err != nil {
		return nil, err
	}
	if _, err := planContinuationRelease(checkpoint.handoff, inspection, retired, answers); err != nil {
		return nil, err
	}
	return i.rememberedApprovalRequests(checkpoint.handoff, inspection, retired, candidates)
}

func (i *InteractionExecutor) rememberedApprovalRequests(handoff interactionHandoff, inspection scoperun.TreeInspection, retired map[scoperun.ProcessID]bool, candidates []runs.RememberedRuleCandidate) ([]approval.RememberRequest, error) {
	requests := make([]approval.RememberRequest, 0, len(candidates))
	for _, candidate := range candidates {
		target, found := handoff.inputs[candidate.RequestID]
		if !found || retired[target.processID] {
			return nil, fmt.Errorf("%w: remembered invocation has no captured target", runs.ErrExecutorStateLost)
		}
		waiting, approvalWait, err := capturedApproval(inspection, target)
		if err != nil {
			return nil, err
		}
		if !approvalWait {
			return nil, fmt.Errorf("%w: remembered invocation has no current approval wait", runs.ErrExecutorStateLost)
		}
		request, err := i.rememberedApprovalRequest(target, waiting, candidate)
		if err != nil {
			return nil, err
		}
		requests = append(requests, request)
	}
	return requests, nil
}

func capturedApproval(inspection scoperun.TreeInspection, target interactionInputTarget) (runs.ApprovalPrompt, bool, error) {
	process, found := inspection.Process(target.processID)
	if !found {
		return runs.ApprovalPrompt{}, false, errors.New("execution: input process is absent")
	}
	for _, wait := range process.Waits {
		if wait.Key != target.waitKey {
			continue
		}
		prompt, err := runinput.DecodePrompt(wait.Question.JSON())
		if err != nil {
			return runs.ApprovalPrompt{}, false, err
		}
		approval, ok := prompt.(runs.ApprovalPrompt)
		return approval, ok, nil
	}
	return runs.ApprovalPrompt{}, false, nil
}

func (i *InteractionExecutor) rememberedApprovalRequest(target interactionInputTarget, waiting runs.ApprovalPrompt, candidate runs.RememberedRuleCandidate) (approval.RememberRequest, error) {
	if waiting.Tool != candidate.Request.Tool || waiting.SourceFingerprint != candidate.Request.SourceFingerprint {
		return approval.RememberRequest{}, fmt.Errorf("%w: remembered invocation authority differs from its wait", runs.ErrExecutorStateLost)
	}
	if !target.approvalInputSchema.Valid() {
		return approval.RememberRequest{}, fmt.Errorf("%w: approval input schema is missing", runs.ErrExecutorStateLost)
	}
	if err := target.approvalInputSchema.Validate([]byte(candidate.EffectiveArguments.Canonical())); err != nil {
		return approval.RememberRequest{}, fmt.Errorf("%w: remembered invocation does not satisfy its Tool schema: %w", runs.ErrInvalidInterruptResponse, err)
	}
	subject, err := i.config.ToolInterpreter.ApprovalSubject(candidate.Request.Tool, candidate.EffectiveArguments)
	if err != nil {
		if errors.Is(err, tool.ErrInvalidArguments) {
			return approval.RememberRequest{}, fmt.Errorf("%w: remembered invocation arguments: %w", runs.ErrInvalidInterruptResponse, err)
		}
		return approval.RememberRequest{}, fmt.Errorf("execution: derive remembered Tool approval subject: %w", err)
	}
	request := candidate.Request
	request.Subject = approval.InvocationSubject(subject)
	return request, nil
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

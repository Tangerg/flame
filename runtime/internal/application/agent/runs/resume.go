package runs

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

func (c *Coordinator) Resume(ctx context.Context, cmd ResumeCommand) (StartResult, error) {
	cmd = cmd.clone()
	if cmd.Acceptance != nil {
		if err := cmd.Acceptance.Validate(); err != nil {
			return StartResult{}, fmt.Errorf("%w: %w", ErrInvalidInterruptResponse, err)
		}
		accepted, found, err := lookupAcceptedCommand(ctx, c.commandAcceptances, *cmd.Acceptance, CommandResumeOpening)
		if err != nil || found {
			return accepted, err
		}
	}
	sess, runAdmission, err := c.claimResume(ctx, cmd.RunID)
	if err != nil {
		return StartResult{}, err
	}
	defer runAdmission.Release()
	parked, err := c.readParkedTree(ctx, cmd)
	if err != nil {
		return StartResult{}, err
	}
	prepared, err := c.prepareResume(ctx, sess, parked, cmd)
	if err != nil {
		return StartResult{}, err
	}
	return c.openResumedSegment(ctx, sess, &runAdmission, parked, prepared, cmd)
}

type parkedTree struct {
	pending Pending
	items   map[identity.ItemID]transcript.Item
	runs    []run.Run
}

func (c *Coordinator) readParkedTree(ctx context.Context, cmd ResumeCommand) (parkedTree, error) {
	pending, found, err := c.interrupts.Get(ctx, cmd.RunID)
	if err != nil {
		return parkedTree{}, err
	}
	if !found {
		return parkedTree{}, ErrInterruptNotOpen
	}
	items, err := pendingItems(ctx, c.items, pending)
	if err != nil {
		return parkedTree{}, err
	}
	runs, err := c.runs.Tree(ctx, pending.Root().RunID)
	if err != nil {
		return parkedTree{}, err
	}
	if err := validatePendingRunTree(pending, runs); err != nil {
		return parkedTree{}, err
	}
	if err := checkResumeCapabilities(pending, runs, cmd); err != nil {
		return parkedTree{}, err
	}
	return parkedTree{pending: pending, items: items, runs: runs}, nil
}

type preparedResume struct {
	acceptance   ResumeAcceptance
	answers      []InterruptAnswer
	waiting      ExecutionContinuation
	continuation *treeContinuation
	segmentID    identity.SegmentID
	input        *ResumeInput
}

func (c *Coordinator) prepareResume(ctx context.Context, sess session.Session, parked parkedTree, cmd ResumeCommand) (preparedResume, error) {
	segmentID := c.segments.newSegmentID()
	var input *ResumeInput
	if len(cmd.Input) > 0 {
		value, err := NewResumeInput(userMessageItemID(segmentID), cmd.Input)
		if err != nil {
			return preparedResume{}, err
		}
		input = &value
	}
	sessionID, pending := sess.ID(), parked.pending
	acceptance, err := prepareResumeAcceptance(sessionID, pending, parked.items, cmd.Responses)
	if err != nil {
		return preparedResume{}, err
	}
	for _, change := range acceptance.itemChanges {
		item := change.State()
		parked.items[item.ID()] = item
	}
	answers, err := pending.settledAnswers(sessionID, parked.items)
	if err != nil {
		return preparedResume{}, fmt.Errorf("runs: prepare resume acceptance: %w", err)
	}
	ruleCandidates, err := rememberedRuleCandidates(sessionID, sess.Workspace().Path(), pending, parked.items, answers)
	if err != nil {
		return preparedResume{}, fmt.Errorf("runs: prepare remembered rule candidates: %w", err)
	}
	rootContinuation := pending.Root()
	if rootContinuation.RunID.IsZero() {
		return preparedResume{}, errors.New("runs: pending interrupt set has no root continuation")
	}
	checkpoint, err := c.checkpoints.ReadWaitingCheckpoint(ctx, rootContinuation.MemberID)
	if err != nil {
		return preparedResume{}, err
	}
	waiting, err := waitingContinuationFromPending(pending, checkpoint, parked.runs, sess)
	if err != nil {
		return preparedResume{}, fmt.Errorf("runs: prepare waiting continuation: %w", err)
	}
	requests, err := c.continuation.PrepareContinuation(ctx, waiting, answers, ruleCandidates)
	if err != nil {
		return preparedResume{}, err
	}
	for _, request := range requests {
		rule, err := c.approvalRules.PrepareRule(ctx, request)
		if err != nil {
			return preparedResume{}, fmt.Errorf("runs: prepare remembered approval rule: %w", err)
		}
		acceptance.rememberedRules = append(acceptance.rememberedRules, rule)
	}
	continuation, err := treeContinuationForAnswers(pending, parked.runs, parked.items)
	if err != nil {
		return preparedResume{}, err
	}
	return preparedResume{
		acceptance: acceptance, answers: answers, waiting: waiting, continuation: continuation,
		segmentID: segmentID, input: input,
	}, nil
}

func (c *Coordinator) openResumedSegment(
	ctx context.Context,
	sess session.Session,
	runAdmission *ownership.RunAdmission,
	parked parkedTree,
	prepared preparedResume,
	cmd ResumeCommand,
) (_ StartResult, err error) {
	sessionID, waiting := sess.ID(), prepared.waiting
	ref := ExecutorRef{SessionID: sessionID, ExecutorID: waiting.ExecutorID}
	cold, err := c.continuation.StageColdContinuation(ctx, waiting)
	if err != nil {
		return StartResult{}, err
	}
	var staged *stagedExecutionHandoff
	var stageLive func(context.Context) error
	if cold != nil {
		ref = *cold
		staged = ownStagedExecution(c.segments.releases, ref)
		defer func() { err = staged.abandon(ctx, err, "cold Resume") }()
	} else {
		stageLive = func(stageCtx context.Context) error {
			_, err := c.continuation.StageAcceptedContinuation(stageCtx, waiting)
			return err
		}
	}
	var input []transcript.ContentBlock
	if prepared.input != nil {
		input = prepared.input.Content()
	}
	events, err := c.segments.openSegment(ctx, segmentSpec{
		RunID:        cmd.RunID,
		SegmentID:    prepared.segmentID,
		SessionID:    sessionID,
		WorkspaceCWD: sess.Workspace().Path(),
		Isolated:     sess.Isolated(),
		ExecutorID:   ref.ExecutorID,
		Opening: treeResumption{
			Continuation:          prepared.continuation,
			Input:                 input,
			ResumeAcceptance:      &prepared.acceptance,
			StageLiveContinuation: stageLive,
		},
		CommandAcceptance: cmd.Acceptance,
		admission:         runAdmission,
		staged:            staged,
		DetachActivation:  true,
		BeginExecution: func(beginCtx context.Context) error {
			return c.continuation.BeginContinuation(beginCtx, ref, prepared.answers, prepared.input)
		},
	})
	if err != nil {
		return StartResult{}, err
	}
	if len(prepared.acceptance.rememberedRules) > 0 {
		c.segments.publications.publishApprovalsChanged()
	}
	for _, continuation := range parked.pending.Continuations {
		if continuation.RunID != parked.pending.Root().RunID {
			c.segments.publications.publishRunMoved(sessionID, continuation.RunID)
		}
	}
	c.segments.publications.publishWaitingMoved(sessionID, parked.pending.Root().RunID)
	result := StartResult{RunID: cmd.RunID, SegmentID: prepared.segmentID, Events: events}
	if prepared.input != nil {
		result.UserItemID = prepared.input.ItemID()
	}
	return result, nil
}

func rememberedRuleCandidates(
	sessionID identity.SessionID, workspaceDir string,
	pending Pending,
	items map[identity.ItemID]transcript.Item,
	answers []InterruptAnswer,
) ([]RememberedRuleCandidate, error) {
	candidates := make([]RememberedRuleCandidate, 0, len(answers))
	for index, answer := range answers {
		resolution := answer.Resolution.Approval()
		if resolution == nil || resolution.RememberScope == "" {
			continue
		}
		open := pending.Interrupts[index]
		effective, err := effectiveApprovalArguments(items[answer.InterruptItemID], *resolution)
		if err != nil {
			return nil, fmt.Errorf("item %q: %w", answer.InterruptItemID, err)
		}
		candidates = append(candidates, RememberedRuleCandidate{
			Request: approval.RememberRequest{
				Scope:             resolution.RememberScope,
				SessionID:         sessionID,
				WorkspaceDir:      workspaceDir,
				Tool:              open.Approval.ToolRef,
				SourceFingerprint: open.Approval.SourceFingerprint,
				Decision:          resolution.Decision,
			},
			RequestID:          open.RequestID,
			EffectiveArguments: effective,
		})
	}
	return candidates, nil
}

func effectiveApprovalArguments(item transcript.Item, resolution approval.Resolution) (tool.Arguments, error) {
	if resolution.EditedArguments != "" {
		return tool.ParseArguments(resolution.EditedArguments)
	}
	call, ok := item.ToolCall()
	if !ok {
		return tool.Arguments{}, errors.New("approval item carries no tool invocation")
	}
	if rejected, ok := call.Invocation.Input.Rejected(); ok {
		return tool.ParseArguments(rejected)
	}
	return call.Invocation.Input.Arguments(), nil
}

func (c *Coordinator) claimResume(ctx context.Context, runID identity.RunID) (session.Session, ownership.RunAdmission, error) {
	addressed, found, err := c.runs.Run(ctx, runID)
	if err != nil {
		return session.Session{}, ownership.RunAdmission{}, err
	}
	if !found {
		return session.Session{}, ownership.RunAdmission{}, ErrInterruptNotOpen
	}
	sessionID := addressed.SessionID()
	sess, err := c.sessionReader.Get(ctx, sessionID)
	if err != nil {
		return session.Session{}, ownership.RunAdmission{}, err
	}
	runAdmission, ok, leaseErr := c.admission.AcquireRun(ctx, sessionID, sess.Workspace().Path())
	if leaseErr != nil {
		return session.Session{}, ownership.RunAdmission{}, leaseErr
	}
	if !ok {
		return session.Session{}, ownership.RunAdmission{}, fmt.Errorf("%w: session %q or working tree %q has a run or mutation in flight", run.ErrSessionBusy, sessionID, sess.Workspace().Path())
	}
	return sess, runAdmission, nil
}

func checkResumeCapabilities(pending Pending, parkedRuns []run.Run, cmd ResumeCommand) error {
	root, ok := parkedRoot(pending.Root().RunID, parkedRuns)
	if !ok {
		return errors.New("runs: pending interrupt set has no parked root Run")
	}
	if err := root.CheckResumeCapabilities(cmd.CallerCapabilities); err != nil {
		return fmt.Errorf("runs: run %q: %w", cmd.RunID, err)
	}
	return nil
}

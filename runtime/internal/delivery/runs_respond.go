package delivery

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
)

func (s *Handler) RespondRun(ctx context.Context, in protocol.RespondRunRequest) (*protocol.Responded, error) {
	if in.HistoryID == "" || in.Condition == "" {
		return nil, protocol.ErrInvalidParams
	}
	evidence, err := s.admitRunCommand(ctx, runs.CommandResumeOpening, func(command *runs.CommandIdentity) error {
		return s.respond(ctx, in, command)
	})
	if err != nil {
		return nil, err
	}
	return responseAdmission(evidence)
}

func (s *Handler) respond(ctx context.Context, in protocol.RespondRunRequest, command *runs.CommandIdentity) error {
	input, err := s.decodeRunInput(ctx, in.Input)
	if err != nil {
		return err
	}
	caller := s.runCapabilities()
	set, err := s.readOpenSet(ctx, in.SessionKey, in.RootRunID)
	if err != nil {
		return err
	}
	action := s.answerAction(ctx, set.Root)
	if err := requireAnswerAction(action, in.Condition); err != nil {
		return err
	}
	if len(set.Requests) != len(in.Answers) {
		return protocol.ErrAnswersIncomplete
	}
	seen := make(map[string]bool, len(in.Answers))
	responses := make([]runs.ResumeResponse, 0, len(in.Answers))
	for _, answer := range in.Answers {
		if seen[answer.RequestID] {
			return protocol.ErrAnswersIncomplete
		}
		seen[answer.RequestID] = true
		itemID, err := requestItemID(answer.RequestID)
		if err != nil {
			return err
		}
		request, ok := set.ByItem(itemID)
		if !ok {
			return protocol.ErrRequestClosed
		}
		response, err := s.answer(ctx, sessions.RequestRow{Set: &set, Request: request}, action, answer)
		if err != nil {
			return err
		}
		responses = append(responses, response)
	}
	err = s.runs.Resume(ctx, runs.ResumeCommand{SessionID: set.Root.SessionID(), HistoryID: in.HistoryID, SetVersion: set.Root.RequestVersion,
		RunID: set.Root.ID(), Responses: responses, Acceptance: command, Input: input, CallerCapabilities: caller})
	return responseError(err)
}

func responseError(err error) error {
	if err == nil {
		return nil
	}
	if invalid := inputError(err); invalid != nil {
		return invalid
	}
	if uncovered, ok := errors.AsType[*run.InsufficientCapabilitiesError](err); ok {
		return capabilityGap(uncovered.Missing)
	}
	switch {
	case errors.Is(err, runs.ErrCommandKeyConflict):
		return protocol.ErrKeyConflict
	case errors.Is(err, runs.ErrInterruptNotOpen):
		return protocol.ErrRequestClosed
	case errors.Is(err, runs.ErrAnswerSetChanged):
		return protocol.ErrConditionStale
	case errors.Is(err, runs.ErrAnswersIncomplete):
		return protocol.ErrAnswersIncomplete
	case errors.Is(err, runs.ErrInvalidInterruptResponse):
		if field, ok := errors.AsType[*question.FieldError](err); ok {
			return protocol.NewFailure(protocol.ErrAnswerInvalid, field.Error(), err)
		}
		return protocol.ErrAnswerInvalid
	case errors.Is(err, runs.ErrRunFinished):
		return protocol.ErrRunFinished
	case errors.Is(err, runs.ErrRunStopping):
		return protocol.ErrRunStopping
	case errors.Is(err, runs.ErrPreviewChanged):
		return protocol.ErrPreviewChanged
	case errors.Is(err, runs.ErrPreviewExpired):
		return protocol.ErrPreviewExpired
	case errors.Is(err, runs.ErrEditForbidden):
		return protocol.ErrAnswerInvalid
	case errors.Is(err, approval.ErrRuleConflict):
		return protocol.ErrRuleConflict
	case errors.Is(err, approval.ErrSourceAuthorityChanged), errors.Is(err, runs.ErrProposalChanged):
		return protocol.ErrProposalChanged
	case errors.Is(err, run.ErrSessionBusy):
		return protocol.ErrConditionStale
	case errors.Is(err, runs.ErrRunNotFound):
		return protocol.ErrNotFound
	case errors.Is(err, plugin.ErrStale):
		return pluginChanged(err)
	default:
		return err
	}
}

func (s *Handler) answer(ctx context.Context, row sessions.RequestRow, action protocol.Action, answer protocol.Answer) (runs.ResumeResponse, error) {
	response := runs.ResumeResponse{ItemID: row.Request.Item.ID()}
	if row.Request.Approval != nil {
		return s.approvalAnswer(ctx, row, action, answer, response)
	}
	prompt, ok := row.Request.Item.Question()
	if !ok {
		return response, protocol.ErrRequestClosed
	}
	var err error
	switch {
	case prompt.Review != nil:
		response.Resolution, err = run.NewPlanReviewAnswer(plan.Decision{Verdict: plan.ReviewVerdict(answer.Decision), Reason: answer.Reason})
	case answer.Decision == protocol.DecisionAnswer:
		response.Resolution, err = run.NewQuestionAnswer(answer.Values)
	default:
		return response, protocol.ErrAnswerInvalid
	}
	if err != nil {
		return response, protocol.ErrAnswerInvalid
	}
	return response, nil
}

func (s *Handler) approvalAnswer(ctx context.Context, row sessions.RequestRow, action protocol.Action, answer protocol.Answer, response runs.ResumeResponse) (runs.ResumeResponse, error) {
	if answer.Decision != protocol.DecisionAllow && answer.Decision != protocol.DecisionDeny {
		return response, protocol.ErrAnswerInvalid
	}
	var scope approval.Scope
	var edit *tool.Arguments
	if answer.Preview != nil {
		captured, err := s.confirmedApproval(ctx, row, action.Condition, answer)
		if err != nil {
			return response, err
		}
		response.ProposalDigest = captured.ProposalDigest
		response.PreviewExpiresAt = captured.ExpiresAt
		response.RulesVersion = captured.RulesVersion
		edit = captured.EditedArguments
		scope = captured.Scope
	} else {
		response.ProposalDigest = proposal(row, row.Request.Approval.Arguments).Digest
	}
	verdict, err := approval.Resolve(approval.Decision(answer.Decision), scope, edit, strings.TrimSpace(answer.Reason))
	if err != nil {
		return response, protocol.ErrAnswerInvalid
	}
	response.Resolution, err = run.NewApprovalAnswer(verdict)
	if err != nil {
		return response, protocol.ErrAnswerInvalid
	}
	return response, nil
}

func responseAdmission(record operation.CommandEvidence) (*protocol.Responded, error) {
	if len(record.Answered) == 0 {
		return nil, operation.ErrOutcomeConflict
	}
	result := &protocol.Responded{RootRunID: record.RunID}
	for _, item := range record.Answered {
		result.Resolutions = append(result.Resolutions, protocol.ResolvedRequest{
			RequestID: requestID(item.ID()), ItemID: item.ID().String(), Resolution: presentResolution(item),
		})
	}
	if record.UserItemID != "" {
		input, err := inputAdmission(record)
		if err != nil {
			return nil, err
		}
		result.Delivery = &input
	}
	return result, nil
}

// presentResolution says how the request of an Item ended that has a decision.
func presentResolution(item transcript.Item) protocol.Resolution {
	stamp := item.Decision()
	resolution := protocol.Resolution{At: stamp.At, ResolvedBy: protocol.ResolvedBy(stamp.By), RuleID: stamp.RuleID, ProposalDigest: stamp.ProposalDigest}
	if stamp.By != transcript.ResolutionOwnerUser {
		return resolution
	}
	if call, ok := item.ToolCall(); ok {
		resolution.Decision = protocol.AnswerDecision(call.Approval.Decision())
		resolution.Reason = call.Approval.Reason()
		return resolution
	}
	prompt, _ := item.Question()
	if review := prompt.Review; review != nil {
		resolution.Decision = protocol.AnswerDecision(review.Decision.Verdict)
		resolution.Reason = review.Decision.Reason
		return resolution
	}
	resolution.Decision, resolution.Values = protocol.DecisionAnswer, prompt.Answers
	return resolution
}

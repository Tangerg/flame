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
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
)

func (h *handler) admitResponse(ctx context.Context, in protocol.RespondRunRequest, intent runs.CommandIdentity) error {
	input, err := h.decodeRunInput(ctx, in.Input)
	if err != nil {
		return err
	}
	caller := h.runCapabilities()
	set, err := h.readOpenSet(ctx, in.SessionKey, in.RootRunID)
	if err != nil {
		return err
	}
	action := h.answerAction(ctx, set.Root)
	if err := requireAnswerAction(action, in.Condition); err != nil {
		return err
	}
	if len(set.Requests) != len(in.Answers) {
		return protocol.ErrAnswersIncomplete
	}
	responses := make(map[identity.ItemID]runs.ResumeResponse, len(in.Answers))
	for _, answer := range in.Answers {
		itemID, err := requestItemID(answer.RequestID)
		if err != nil {
			return err
		}
		if _, duplicate := responses[itemID]; duplicate {
			return protocol.ErrAnswersIncomplete
		}
		request, ok := set.ByItem(itemID)
		if !ok {
			return protocol.ErrRequestClosed
		}
		responses[itemID], err = h.answer(ctx, sessions.RequestRow{Set: &set, Request: request}, action, answer)
		if err != nil {
			return err
		}
	}
	err = h.Runs.Resume(ctx, runs.ResumeCommand{SessionID: set.Root.SessionID(), HistoryID: in.HistoryID, SetVersion: set.Root.RequestVersion,
		RunID: set.Root.ID(), Responses: responses, Acceptance: &intent, Input: input, CallerCapabilities: caller})
	return wireResponseError(err)
}

func wireResponseError(err error) error {
	if err == nil {
		return nil
	}
	if invalid, known := inputFailure(err); known {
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
	case errors.Is(err, runs.ErrFinished):
		return protocol.ErrRunFinished
	case errors.Is(err, runs.ErrStopping):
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
	case errors.Is(err, runs.ErrNotFound):
		return protocol.ErrNotFound
	case errors.Is(err, plugin.ErrStale):
		return pluginChanged(err)
	default:
		return err
	}
}

func (h *handler) answer(ctx context.Context, row sessions.RequestRow, action protocol.Action, answer protocol.Answer) (runs.ResumeResponse, error) {
	if row.Request.Approval != nil {
		return h.approvalAnswer(ctx, row, action, answer)
	}
	var response runs.ResumeResponse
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
	case answer.Decision == protocol.DecisionDecline:
		response.Resolution = run.NewQuestionRefusal()
	default:
		return response, protocol.ErrAnswerInvalid
	}
	if err != nil {
		return response, protocol.ErrAnswerInvalid
	}
	return response, nil
}

func (h *handler) approvalAnswer(ctx context.Context, row sessions.RequestRow, action protocol.Action, answer protocol.Answer) (runs.ResumeResponse, error) {
	var response runs.ResumeResponse
	if answer.Decision != protocol.DecisionAllow && answer.Decision != protocol.DecisionDeny {
		return response, protocol.ErrAnswerInvalid
	}
	var scope approval.Scope
	var edit *tool.Arguments
	if answer.Preview != nil {
		captured, err := h.confirmedApproval(ctx, row, action.Condition, answer)
		if err != nil {
			return response, err
		}
		response.ProposalDigest = captured.ProposalDigest
		response.PreviewExpiresAt = captured.ExpiresAt
		edit = captured.EditedArguments
		scope = captured.Scope
	} else {
		prompt := row.Request.Approval
		target, err := prompt.Tool.Ref.ApprovalTarget(prompt.Arguments)
		if err != nil {
			return response, err
		}
		response.ProposalDigest = proposal(row, target).Digest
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
		result.Delivery = input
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
	resolution.Decision, resolution.Values = protocol.DecisionAnswer, question.CloneAll(prompt.Answers)
	if prompt.Declined {
		resolution.Decision = protocol.DecisionDecline
	}
	return resolution
}

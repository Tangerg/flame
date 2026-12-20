package delivery

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framehost "github.com/Tangerg/frame/sdk/go/host"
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
	caller, err := s.negotiateCapabilities(ctx)
	if err != nil {
		return err
	}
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
			return protocol.ErrAnswerInvalid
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
	_, err = s.runs.Resume(ctx, runs.ResumeCommand{SessionID: set.Root.SessionID(), HistoryID: in.HistoryID, SetVersion: set.Root.RequestVersion,
		RunID: set.Root.ID(), Responses: responses, Acceptance: command, Input: input, CallerCapabilities: caller})
	return responseError(err)
}

func responseError(err error) error {
	if err == nil {
		return nil
	}
	if uncovered, ok := errors.AsType[*run.InsufficientCapabilitiesError](err); ok {
		return capabilityGap(uncovered.Missing)
	}
	switch {
	case errors.Is(err, runs.ErrCommandKeyConflict):
		return protocol.ErrIdempotencyConflict
	case errors.Is(err, runs.ErrInterruptNotOpen):
		return protocol.ErrRequestClosed
	case errors.Is(err, runs.ErrAnswerSetChanged):
		return protocol.ErrConditionStale
	case errors.Is(err, runs.ErrAnswersIncomplete):
		return protocol.ErrAnswersIncomplete
	case errors.Is(err, runs.ErrInvalidInterruptResponse):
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
		return protocol.ErrEditForbidden
	case errors.Is(err, approval.ErrRuleConflict):
		return protocol.ErrRuleConflict
	case errors.Is(err, approval.ErrSourceAuthorityChanged), errors.Is(err, runs.ErrProposalChanged):
		return protocol.ErrProposalChanged
	case errors.Is(err, run.ErrSessionBusy):
		return protocol.ErrSessionBusy
	case errors.Is(err, runs.ErrRunNotFound):
		return protocol.ErrRunNotFound
	case errors.Is(err, runs.ErrOriginalSourcePending):
		return wireOriginalSourcePending(err)
	case errors.Is(err, runs.ErrInstallationChanged), errors.Is(err, framehost.ErrStaleBinding):
		return pluginChanged(err)
	default:
		return err
	}
}

func (s *Handler) answer(ctx context.Context, row sessions.RequestRow, action protocol.Action, answer protocol.Answer) (runs.ResumeResponse, error) {
	item := row.Request.Item
	response := runs.ResumeResponse{ItemID: item.ID()}
	var err error
	switch {
	case row.Request.Approval != nil:
		if answer.Decision != protocol.DecisionAllow && answer.Decision != protocol.DecisionDeny {
			return response, protocol.ErrAnswerInvalid
		}
		var scope approval.Scope
		var edit *tool.Arguments
		if answer.Preview != nil {
			captured, err := s.confirmedApproval(ctx, row, action.Condition.Token, answer)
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
		verdict, resolveErr := approval.Resolve(approval.Decision(answer.Decision), scope, edit, strings.TrimSpace(answer.Reason))
		if resolveErr != nil {
			return response, protocol.ErrAnswerInvalid
		}
		response.Resolution, err = run.NewApprovalAnswer(verdict)
	default:
		prompt, ok := item.Question()
		if !ok {
			return response, protocol.ErrRequestClosed
		}
		if prompt.Review != nil {
			presented, presentErr := s.presentRequest(row, action)
			if presentErr != nil {
				return response, presentErr
			}
			response.ProposalDigest = presented.Options.Digest
			response.Resolution, err = run.NewPlanReviewAnswer(plan.Decision{Verdict: plan.ReviewVerdict(answer.Decision), Reason: answer.Reason})
		} else {
			fields := questionFields(prompt)
			values := make([][]string, len(fields))
			switch answer.Decision {
			case protocol.DecisionAnswer:
				if len(answer.Values) != len(fields) {
					return response, protocol.ErrAnswerInvalid
				}
				for index, field := range fields {
					at := slices.IndexFunc(answer.Values, func(v protocol.Value) bool { return v.FieldID == field.ID })
					if at < 0 {
						return response, protocol.ErrAnswerInvalid
					}
					value, valid := questionValue(field, answer.Values[at])
					if !valid {
						return response, protocol.ErrAnswerInvalid
					}
					values[index] = value
				}
			case protocol.DecisionDecline:
				response.Declined = true
			default:
				return response, protocol.ErrAnswerInvalid
			}
			response.Resolution, err = run.NewQuestionAnswer(values)
		}
	}
	if err != nil {
		return response, protocol.ErrAnswerInvalid
	}
	return response, nil
}

func questionValue(field protocol.Field, value protocol.Value) ([]string, bool) {
	if value.Integer != nil || value.Boolean != nil {
		return nil, false
	}
	if value.Text == nil && value.ChoiceID == "" && value.ChoiceIDs == nil && value.CustomText == nil {
		return nil, !field.Required
	}
	if field.Kind == protocol.FieldText {
		if value.Text == nil || value.ChoiceID != "" || value.ChoiceIDs != nil || value.CustomText != nil {
			return nil, false
		}
		return []string{*value.Text}, true
	}
	if value.Text != nil {
		return nil, false
	}
	ids := value.ChoiceIDs
	if field.Kind == protocol.FieldSingle {
		if ids != nil || (value.ChoiceID != "") == (value.CustomText != nil) {
			return nil, false
		}
		if value.ChoiceID != "" {
			ids = []string{value.ChoiceID}
		}
	} else if value.ChoiceID != "" || ids == nil {
		return nil, false
	}
	var values []string
	for _, id := range ids {
		index := slices.IndexFunc(field.Choices, func(choice protocol.Choice) bool { return choice.ID == id })
		if index < 0 {
			return nil, false
		}
		values = append(values, field.Choices[index].Label)
	}
	if value.CustomText != nil {
		if !field.AllowCustom || strings.TrimSpace(*value.CustomText) == "" {
			return nil, false
		}
		if slices.ContainsFunc(field.Choices, func(choice protocol.Choice) bool { return choice.Label == *value.CustomText }) {
			return nil, false
		}
		values = append(values, *value.CustomText)
	}
	return values, !field.Required || len(values) > 0
}

func responseAdmission(record operation.CommandEvidence) (*protocol.Responded, error) {
	if record.Removed {
		return nil, protocol.ErrRequestClosed
	}
	if len(record.Answered) == 0 {
		return nil, operation.ErrOutcomeConflict
	}
	result := &protocol.Responded{RootRunID: record.RunID, Next: protocol.ResponseResuming}
	for _, item := range record.Answered {
		result.Resolutions = append(result.Resolutions, presentResolution(item))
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

func presentResolution(item transcript.Item) protocol.Resolution {
	stamp := item.Decision()
	resolution := protocol.Resolution{RequestID: requestID(item.ID()), ItemID: item.ID().String(), At: stamp.At, ResolvedBy: protocol.ResolvedBy(stamp.By), RuleID: stamp.RuleID, ProposalDigest: stamp.ProposalDigest}
	if stamp.By != transcript.ResolutionOwnerUser {
		resolution.Decision = "withdrawn"
		return resolution
	}
	if call, ok := item.ToolCall(); ok {
		resolution.Decision = string(call.Approval.Decision())
		resolution.Reason = call.Approval.Reason()
		return resolution
	}
	prompt, _ := item.Question()
	if prompt.Review != nil {
		resolution.Decision = string(prompt.Review.Decision.Verdict)
		resolution.Reason = prompt.Review.Decision.Reason
		return resolution
	}
	if stamp.Declined {
		resolution.Decision = string(protocol.DecisionDecline)
		return resolution
	}
	resolution.Decision = string(protocol.DecisionAnswer)
	for index, field := range questionFields(prompt) {
		if field.Sensitive {
			continue
		}
		value := protocol.Value{FieldID: field.ID}
		if field.Kind == protocol.FieldMulti {
			value.ChoiceIDs = []string{}
		}
		for _, text := range prompt.Answers[index] {
			if field.Kind == protocol.FieldText {
				value.Text = new(text)
				continue
			}
			option := slices.IndexFunc(field.Choices, func(c protocol.Choice) bool { return c.Label == text })
			if option < 0 {
				value.CustomText = new(text)
				continue
			}
			if field.Kind == protocol.FieldSingle {
				value.ChoiceID = field.Choices[option].ID
			} else {
				value.ChoiceIDs = append(value.ChoiceIDs, field.Choices[option].ID)
			}
		}
		resolution.Values = append(resolution.Values, value)
	}
	return resolution
}

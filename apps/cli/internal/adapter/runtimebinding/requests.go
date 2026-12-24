package runtimebinding

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func reviewTarget(request protocol.Request) conversation.ReviewTarget {
	target := conversation.ReviewTarget{SessionKey: request.SessionKey, RequestID: request.ID, RootRunID: request.RootRunID, RunID: request.RunID, ItemID: request.ItemID}
	if request.Answer.Allowed && request.Answer.Condition != nil {
		target.Condition = request.Answer.Condition.Token
	}
	return target
}

const (
	questionTitle   = "Question"
	planReviewTitle = "Plan review"
)

func projectQuestion(request protocol.Request) (conversation.Question, error) {
	q := conversation.Question{ReviewTarget: reviewTarget(request), Title: questionTitle}
	if request.Kind == protocol.RequestPlanReview {
		q.Title = planReviewTitle
		q.Plan = conversation.ClonePlan(request.Options.Plan)
		if q.Plan == nil {
			return q, runtimeContractViolation("plan review has no plan")
		}
		choice := conversation.QuestionField{Prompt: request.Prompt, Kind: conversation.QuestionSingle}
		for _, decision := range request.Options.Allowed {
			label := ""
			switch decision {
			case protocol.DecisionApprovePlan:
				label = "Approve plan"
			case protocol.DecisionRequestChanges:
				label = "Request changes"
			case protocol.DecisionRejectPlan:
				label = "Reject plan"
			default:
				return q, runtimeContractViolation("unsupported plan decision %q", decision)
			}
			choice.Options = append(choice.Options, protocol.Choice{ID: string(decision), Label: label})
		}
		q.Fields = []conversation.QuestionField{choice, {Prompt: "Reason", Kind: conversation.QuestionText}}
		return q, q.Validate()
	}
	for _, field := range request.Options.Fields {
		f := conversation.QuestionField{ID: field.ID, Prompt: field.Label, Options: slices.Clone(field.Choices), AllowCustom: field.AllowCustom}
		if field.Description != "" {
			f.Header, f.Prompt = field.Label, field.Description
		}
		switch field.Kind {
		case protocol.FieldText:
			f.Kind = conversation.QuestionText
		case protocol.FieldSingle:
			f.Kind = conversation.QuestionSingle
		case protocol.FieldMulti:
			f.Kind = conversation.QuestionMulti
		default:
			return q, fmt.Errorf("%w: field type %q", conversation.ErrUnsupportedInterrupt, field.Kind)
		}
		q.Fields = append(q.Fields, f)
	}
	return q, q.Validate()
}

// settledQuestion puts each question beside its answer. Runtime joins the
// questions line by line and omits the skipped ones from its result, so they
// pair up only while every question is one line.
func settledQuestion(body protocol.ItemBody) string {
	var values []protocol.Value
	outcome := "Not answered"
	for _, resolution := range body.Decisions {
		switch protocol.AnswerDecision(resolution.Decision) {
		case protocol.DecisionAnswer:
			values, outcome = resolution.Values, ""
		case protocol.DecisionDecline:
			outcome = "Declined"
		}
	}
	questions, answers := strings.Split(body.Prompt, "\n"), body.Result
	if len(values) != len(questions) {
		lines := []string{body.Prompt}
		for _, answer := range answers {
			lines = append(lines, "  "+answer.Text)
		}
		if outcome != "" {
			lines = append(lines, "  "+outcome)
		}
		return strings.Join(lines, "\n")
	}
	lines := make([]string, 0, 2*len(questions))
	for index, value := range values {
		answer := "Skipped"
		if len(answers) > 0 && (value.Text != nil || value.ChoiceID != "" || len(value.ChoiceIDs) > 0 || value.CustomText != nil) {
			answer = strings.TrimPrefix(answers[0].Text, questions[index]+" · ")
			answers = answers[1:]
		}
		lines = append(lines, questions[index], "  "+answer)
	}
	return strings.Join(lines, "\n")
}

func settledPlanReview(body protocol.ItemBody) string {
	outcome := "Not reviewed"
	for _, resolution := range body.Decisions {
		switch protocol.AnswerDecision(resolution.Decision) {
		case protocol.DecisionApprovePlan:
			outcome = "Approved"
		case protocol.DecisionRequestChanges:
			outcome = "Changes requested"
		case protocol.DecisionRejectPlan:
			outcome = "Rejected"
		}
		if resolution.Reason != "" {
			outcome += " · " + resolution.Reason
		}
	}
	return outcome
}

func projectRequest(req protocol.Request, block conversation.Block) (conversation.Interrupt, error) {
	switch req.Kind {
	case protocol.RequestApproval:
		p := req.Options.Proposal
		if p == nil || block.Tool == nil || p.Tool.Name != block.Tool.Name || p.Tool.Origin != block.Tool.Origin || !bytes.Equal(p.Arguments, block.Tool.ArgumentsJSON) {
			return nil, runtimeContractViolation("approval %s does not match the displayed invocation", req.ID)
		}
		title := "Approve " + p.Tool.Name
		if block.Tool.Builtin().Category() == builtin.CategoryEdit {
			title = "Approve edit"
		}
		return conversation.Approval{ReviewTarget: reviewTarget(req), Title: title, Tool: block.Tool, Risk: p.Risk.Level,
			Reasons: p.Risk.Reasons, EditablePaths: req.Options.EditablePaths, Remember: req.Options.Remember}, nil
	case protocol.RequestQuestion, protocol.RequestPlanReview:
		if block.Question == nil {
			return nil, runtimeContractViolation("request %q has no prompt", req.ID)
		}
		return *block.Question, nil
	default:
		return nil, fmt.Errorf("%w: request %q: %s", conversation.ErrUnsupportedInterrupt, req.ID, req.Options.Reason)
	}
}

func (r *Connection) PreviewApproval(ctx context.Context, a conversation.Approval, d conversation.ApprovalAnswer) (*protocol.ApprovalPreview, error) {
	if err := conversation.ValidateAnswer(a, d); err != nil {
		return nil, err
	}
	var rememberID string
	for _, choice := range a.Remember {
		if d.Remember == choice.Scope {
			rememberID = choice.ID
		}
	}
	preview, err := r.client.PreviewApproval(ctx, protocol.PreviewRequest{
		SessionKey: a.SessionKey, RequestID: a.RequestID, Condition: a.Condition, Decision: protocol.ApprovalRuleDecision(d.Decision),
		Arguments: d.ArgumentOverride.JSON(), RememberID: rememberID,
	})
	if err != nil {
		return nil, classifyError(err)
	}
	return preview, nil
}

func questionAnswer(q conversation.Question, answer conversation.QuestionAnswer) (protocol.Answer, error) {
	out := protocol.Answer{RequestID: q.RequestID, Decision: protocol.DecisionAnswer}
	for i, field := range q.Fields {
		value := protocol.Value{FieldID: field.ID}
		for _, text := range answer.Values[i] {
			if field.Kind == conversation.QuestionText {
				value.Text = new(text)
				continue
			}
			pos := slices.IndexFunc(field.Options, func(option protocol.Choice) bool { return option.Label == text })
			if pos < 0 {
				if !field.AllowCustom || value.CustomText != nil {
					return out, errors.New("invalid custom choice")
				}
				value.CustomText = new(text)
			} else if field.Kind == conversation.QuestionSingle {
				value.ChoiceID = field.Options[pos].ID
			} else {
				value.ChoiceIDs = append(value.ChoiceIDs, field.Options[pos].ID)
			}
		}
		out.Values = append(out.Values, value)
	}
	if q.Plan != nil {
		out.Decision = protocol.AnswerDecision(out.Values[0].ChoiceID)
		if reason := out.Values[1].Text; reason != nil {
			out.Reason = strings.TrimSpace(*reason)
		}
		out.Values = nil
	}
	return out, nil
}

func (r *Connection) RespondRun(ctx context.Context, command conversation.RespondRun) (protocol.Responded, error) {
	if err := command.Validate(); err != nil {
		return protocol.Responded{}, err
	}
	options, err := r.originalCommandOptions(command.CommandID)
	if err != nil {
		return protocol.Responded{}, err
	}
	target := command.Decisions[0].Interrupt.Target()
	req := protocol.RespondRunRequest{SessionKey: target.SessionKey, RootRunID: target.RootRunID, Condition: target.Condition}
	for _, entry := range command.Decisions {
		var answer protocol.Answer
		switch prompt := entry.Interrupt.(type) {
		case conversation.Approval:
			d := entry.Answer.(conversation.ApprovalAnswer)
			if (d.Remember != "" || d.ArgumentOverride != nil) && d.Preview == nil {
				return protocol.Responded{}, errors.New("approval changes require a reviewed preview")
			}
			answer = protocol.Answer{RequestID: prompt.RequestID, Decision: d.Decision, Reason: d.Reason, Preview: d.Preview}
		case conversation.Question:
			answer, err = questionAnswer(prompt, entry.Answer.(conversation.QuestionAnswer))
			if err != nil {
				return protocol.Responded{}, err
			}
		default:
			return protocol.Responded{}, conversation.ErrUnsupportedInterrupt
		}
		req.Answers = append(req.Answers, answer)
	}
	result, err := r.client.RespondRun(ctx, req, options)
	if err != nil {
		return protocol.Responded{}, classifyError(err)
	}
	if result == nil || result.RootRunID != target.RootRunID {
		return protocol.Responded{}, runtimeContractViolation("runs.respond returned another root")
	}
	return *result, nil
}

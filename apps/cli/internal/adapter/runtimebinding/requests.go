package runtimebinding

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func reviewTarget(request protocol.Request) conversation.ReviewTarget {
	return conversation.ReviewTarget{SessionKey: request.SessionKey, RequestID: request.ID, RootRunID: request.RootRunID, RunID: request.RunID, ItemID: request.ItemID, Condition: request.Answer.Condition}
}

func questionRecord(item protocol.Item) conversation.QuestionRecord {
	record := conversation.QuestionRecord{Kind: protocol.RequestQuestion, Fields: item.Body.Fields}
	if item.Kind == protocol.ItemPlanReview {
		record.Kind = protocol.RequestPlanReview
	}
	if resolution := item.Body.Resolution; resolution != nil {
		record.Decision, record.Values, record.Reason = resolution.Decision, resolution.Values, resolution.Reason
	}
	return record
}

func projectRequest(req protocol.Request, block *conversation.Block) (conversation.Interrupt, error) {
	switch req.Kind {
	case protocol.RequestApproval:
		p := req.Options.Proposal
		if p == nil || block == nil || block.Tool == nil || p.Tool.Name != block.Tool.Name || p.Tool.Origin != block.Tool.Origin || !bytes.Equal(p.Arguments, block.Tool.ArgumentsJSON) {
			return nil, runtimeContractViolation("approval %s does not match the displayed invocation", req.ID)
		}
		title := "Approve " + conversation.ToolLabel(p.Tool)
		if block.Tool.Builtin().Category() == builtin.CategoryEdit {
			title = "Approve edit"
		}
		return conversation.Approval{ReviewTarget: reviewTarget(req), Title: title, Tool: block.Tool, Risk: p.Risk.Level,
			Reasons: p.Risk.Reasons, EditablePaths: req.Options.EditablePaths, Remember: req.Options.Remember}, nil
	case protocol.RequestQuestion:
		return conversation.Question{ReviewTarget: reviewTarget(req), Fields: req.Options.Fields}, nil
	case protocol.RequestPlanReview:
		if req.Options.Plan == nil {
			return nil, runtimeContractViolation("plan review %s has no plan", req.ID)
		}
		return conversation.PlanReview{ReviewTarget: reviewTarget(req), Plan: *req.Options.Plan}, nil
	default:
		return nil, fmt.Errorf("request %q cannot be answered here: %s", req.ID, req.Answer.Reason)
	}
}

func (c *Connection) PreviewApproval(ctx context.Context, a conversation.Approval, d conversation.ApprovalAnswer) (*protocol.ApprovalPreview, error) {
	if err := a.Accept(d); err != nil {
		return nil, err
	}
	var rememberID string
	for _, choice := range a.Remember {
		if d.Remember == choice.Scope {
			rememberID = choice.ID
		}
	}
	preview, err := c.client.PreviewApproval(ctx, protocol.PreviewRequest{
		SessionKey: a.SessionKey, RequestID: a.RequestID, Condition: a.Condition, Decision: protocol.ApprovalRuleDecision(d.Decision),
		Arguments: d.ArgumentOverride.JSON(), RememberID: rememberID,
	})
	if err != nil {
		return nil, classifyError(err)
	}
	return preview, nil
}

func wireAnswer(decision conversation.InterruptDecision) (protocol.Answer, error) {
	answer := protocol.Answer{RequestID: decision.Interrupt.Target().RequestID}
	switch given := decision.Answer.(type) {
	case conversation.ApprovalAnswer:
		if (given.Remember != "" || given.ArgumentOverride != nil) && given.Preview == nil {
			return answer, errors.New("approval changes require a reviewed preview")
		}
		answer.Decision, answer.Reason, answer.Preview = given.Decision, given.Reason, given.Preview
	case conversation.QuestionAnswer:
		answer.Decision, answer.Values = protocol.DecisionAnswer, given.Values
	case conversation.PlanAnswer:
		answer.Decision, answer.Reason = given.Decision, given.Reason
	}
	return answer, nil
}

func (c *Connection) RespondRun(decisions conversation.InterruptDecisions) mutation.Delivery[runworkflow.Admission] {
	var target conversation.ReviewTarget
	if len(decisions) != 0 {
		target = decisions[0].Interrupt.Target()
	}
	return c.admission("runs.respond", runworkflow.Admission{SessionID: target.SessionID, RootRunID: target.RootRunID}, func(ctx context.Context, options protocol.CommandOptions) (runworkflow.Admission, error) {
		if err := decisions.Validate(); err != nil {
			return runworkflow.Admission{}, err
		}
		request := protocol.RespondRunRequest{SessionKey: target.SessionKey, RootRunID: target.RootRunID, Condition: target.Condition}
		for _, decision := range decisions {
			answer, err := wireAnswer(decision)
			if err != nil {
				return runworkflow.Admission{}, err
			}
			request.Answers = append(request.Answers, answer)
		}
		responded, err := c.client.RespondRun(ctx, request, options)
		if err != nil {
			return runworkflow.Admission{}, err
		}
		return runworkflow.Admission{SessionID: target.SessionID, RootRunID: responded.RootRunID}, nil
	})
}

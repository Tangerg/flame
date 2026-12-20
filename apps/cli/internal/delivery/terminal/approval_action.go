package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
)

// Editing leaves the verdict open, so it carries neither decision nor scope.
type approvalAction struct {
	decision protocol.AnswerDecision
	remember protocol.ApprovalRuleScope
}

func approvalOptions(approval *conversation.Approval) []base.Option[approvalAction] {
	var options []base.Option[approvalAction]
	for _, decision := range []protocol.AnswerDecision{protocol.DecisionAllow, protocol.DecisionDeny} {
		label := "Allow"
		if decision == protocol.DecisionDeny {
			label = "Deny"
		}
		options = append(options, base.Option[approvalAction]{Label: label + " once", Value: approvalAction{decision: decision}})
		if approval != nil {
			for _, choice := range approval.Remember {
				options = append(options, base.Option[approvalAction]{Label: label + " · " + choice.Label, Value: approvalAction{decision, choice.Scope}})
			}
		}
	}
	if approval != nil && len(approval.EditablePaths) > 0 {
		options = append(options, base.Option[approvalAction]{Label: "Edit arguments before deciding"})
	}
	return options
}

func (p *interruptPrompts) defaultApprovalAction() approvalAction {
	if p.approval.Risk == protocol.RiskCritical {
		return approvalAction{decision: protocol.DecisionDeny}
	}
	action := approvalAction{decision: protocol.DecisionAllow}
	if p.approvalOverride == nil {
		for _, choice := range p.approval.Remember {
			if string(choice.Scope) == string(p.remember()) && !choice.RequiresExplicitConsent {
				action.remember = choice.Scope
				break
			}
		}
	}
	return action
}

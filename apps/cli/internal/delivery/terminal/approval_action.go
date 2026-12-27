package terminal

import (
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Editing leaves the verdict open, so it carries neither decision nor scope.
type approvalAction struct {
	decision protocol.AnswerDecision
	remember protocol.ApprovalRuleScope
}

// approvalOptions offers each verdict once and for good. The two lasting ones
// share the scope at the given index of what Runtime can remember.
func approvalOptions(approval *conversation.Approval, scope int) []approvalAction {
	var options []approvalAction
	for _, decision := range []protocol.AnswerDecision{protocol.DecisionAllow, protocol.DecisionDeny} {
		options = append(options, approvalAction{decision: decision})
		if scope < len(approval.Remember) {
			options = append(options, approvalAction{decision, approval.Remember[scope].Scope})
		}
	}
	if len(approval.EditablePaths) > 0 {
		options = append(options, approvalAction{})
	}
	return options
}

func (action approvalAction) verb(edited bool) (verdict string) {
	switch action.decision {
	case protocol.DecisionAllow:
		verdict = "Allow"
		if edited {
			verdict = "Allow edited"
		}
	case protocol.DecisionDeny:
		verdict = "Deny"
		if edited {
			verdict = "Deny original"
		}
	default:
		if edited {
			return "Edit arguments again"
		}
		return "Edit arguments first"
	}
	return verdict
}

// label keeps the scope apart, so that a caller can stress how far a lasting
// verdict reaches.
func (action approvalAction) label(edited bool) (verdict, scope string) {
	verdict = action.verb(edited)
	if action.decision == "" {
		return verdict, ""
	}
	if action.remember == "" {
		return verdict + " once", ""
	}
	return "Always " + strings.ToLower(verdict), " " + rememberedSpan(action.remember)
}

func (action approvalAction) compact(edited bool, width int) string {
	if action.decision == "" {
		label := "Edit arguments"
		if edited {
			label = "Edit again"
		}
		if text.Width(label) > width {
			return "Edit"
		}
		return label
	}
	if label, _ := action.label(edited); text.Width(label) <= width {
		return label
	}
	if label, _ := action.label(false); text.Width(label) <= width {
		return label
	}
	if action.remember != "" {
		return action.verb(false) + "+save"
	}
	return action.verb(false)
}

func rememberedSpan(scope protocol.ApprovalRuleScope) string {
	switch scope {
	case protocol.ApprovalRuleScopeWorkspace:
		return "in this workspace"
	case protocol.ApprovalRuleScopeGlobal:
		return "in every workspace"
	default:
		return "in this session"
	}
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

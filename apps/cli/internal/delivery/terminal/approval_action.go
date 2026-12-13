package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
)

// Editing leaves the verdict open, so it carries neither decision nor scope.
type approvalAction struct {
	decision protocol.ApprovalDecision
	remember protocol.RememberScopeKind
}

func approvalOptions() []base.Option[approvalAction] {
	return []base.Option[approvalAction]{
		{Label: "Allow once", Value: approvalAction{decision: protocol.ApprovalApprove}},
		{Label: "Allow for this session", Value: approvalAction{protocol.ApprovalApprove, protocol.RememberSession}},
		{Label: "Allow in this workspace", Value: approvalAction{protocol.ApprovalApprove, protocol.RememberWorkspace}},
		{Label: "Always allow this rule", Value: approvalAction{protocol.ApprovalApprove, protocol.RememberGlobal}},
		{Label: "Deny once", Value: approvalAction{decision: protocol.ApprovalDeny}},
		{Label: "Deny for this session", Value: approvalAction{protocol.ApprovalDeny, protocol.RememberSession}},
		{Label: "Deny in this workspace", Value: approvalAction{protocol.ApprovalDeny, protocol.RememberWorkspace}},
		{Label: "Always deny this rule", Value: approvalAction{protocol.ApprovalDeny, protocol.RememberGlobal}},
		{Label: "Edit arguments before deciding", Value: approvalAction{}},
	}
}

func defaultApprovalAction(preference settings.RememberPreference) approvalAction {
	action := approvalAction{decision: protocol.ApprovalApprove}
	switch preference {
	case settings.RememberSession:
		action.remember = protocol.RememberSession
	case settings.RememberWorkspace:
		action.remember = protocol.RememberWorkspace
	case settings.RememberGlobal:
		action.remember = protocol.RememberGlobal
	}
	return action
}

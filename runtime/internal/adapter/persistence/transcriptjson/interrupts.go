package transcriptjson

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

type Approval struct {
	Decision      approval.Decision `json:"decision"`
	Edit          *tool.Arguments   `json:"editedArguments,omitzero"`
	Reason        string            `json:"reason,omitempty"`
	RememberScope approval.Scope    `json:"rememberScope,omitempty"`
}

func CaptureApproval(r approval.Resolution) Approval {
	return Approval{
		Decision: r.Decision(), Edit: r.EditedArguments(),
		Reason: r.Reason(), RememberScope: r.RememberScope(),
	}
}

func (a Approval) Resolution() (approval.Resolution, error) {
	return approval.Resolve(a.Decision, a.RememberScope, a.Edit, a.Reason)
}

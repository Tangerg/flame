package terminal

import "github.com/Tangerg/flame/apps/cli/internal/domain/conversation"

func (p *interruptPrompts) openApprovalArgumentEditor() {
	if p.approval == nil {
		return
	}
	p.approvalEditor = p.editContext(contextEditorRequest{
		Title:       "Edit tool arguments",
		Description: "The replacement applies once. Use {} to clear the arguments.",
		Content:     p.editableApprovalArguments(),
		Placeholder: "{\n  \"argument\": \"replacement\"\n}",
		Save: func(value string, complete func(error) bool) error {
			override, err := conversation.ParseToolArgumentOverride([]byte(value))
			if err != nil {
				complete(err)
				return nil
			}
			if complete(nil) {
				p.approvalEditor = nil
				p.approvalOverride = override
				p.setApprovalPreview(p.approvalPreviewSections())
				p.setApprovalForm(p.defaultApprovalAction(), p.approvalPane.reason.Text())
				if p.approvalPane.form != nil {
					if err := p.approvalPane.form.Element().RequestFocusFirst(); err != nil {
						p.run.message("could not focus the updated decision: " + err.Error())
					}
				}
				p.approvalDialog.SetDescription("Arguments edited · choose how to proceed")
			}
			return nil
		},
		Dismissed: func() { p.approvalEditor = nil },
	})
}

func (p *interruptPrompts) approvalPreviewSections() []toolSection {
	sections := p.approvalSections
	if p.approvalOverride == nil {
		return sections
	}
	return append([]toolSection{jsonSection("Edited arguments · one-shot", p.editableApprovalArguments())}, sections...)
}

func (p *interruptPrompts) dismissApprovalEditor() {
	if p.approvalEditor == nil {
		return
	}
	p.approvalEditor.Dismiss()
	p.approvalEditor = nil
}

func (p *interruptPrompts) editableApprovalArguments() string {
	if p.approvalOverride != nil {
		return prettyJSON(p.approvalOverride.JSON())
	}
	call := p.approval.Tool
	if call == nil || len(call.ArgumentsJSON) == 0 {
		return "{}"
	}
	return prettyJSON(call.ArgumentsJSON)
}

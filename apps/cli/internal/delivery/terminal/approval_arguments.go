package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

func (p *interruptPrompts) openApprovalArgumentEditor() {
	if p.approval == nil {
		return
	}
	p.approvalEditor = p.editContext(contextEditorRequest{
		Title:       "Edit tool arguments",
		Description: "Review the edited request and choose its scope after saving. Use {} to clear the arguments.",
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
				p.reviewArguments(override)
			}
			return nil
		},
		Dismissed: func() { p.approvalEditor = nil },
	})
}

func (p *interruptPrompts) reviewArguments(override *conversation.ToolArgumentOverride) {
	p.approvalOverride = override
	p.setApprovalPreview(p.approvalPreviewSections())
	p.setApprovalForm(p.defaultApprovalAction(), p.approvalPane.reason.Text())
	if err := p.approvalPane.form.Element().RequestFocusFirst(); err != nil {
		p.run.message("could not focus the updated decision: " + err.Error())
	}
	description := p.approval.Title
	if override != nil {
		description = "Arguments edited · choose how to proceed"
	}
	p.approvalDialog.SetDescription(description)
}

func (p *interruptPrompts) approvalPreviewSections() []toolSection {
	call := *p.approval.Tool
	original := toolSections(call, fullToolDetail)
	if p.approvalOverride == nil {
		return original
	}
	for i := range original {
		original[i].Title = "Original" + format.Separator + original[i].Title
	}
	var edited []toolSection
	if preview, ok := invocationPreview(call.Builtin(), p.approvalOverride.JSON()); ok {
		preview.Title = "Edited" + format.Separator + preview.Title
		edited = append(edited, preview)
	}
	edited = append(edited, jsonSection("Edited arguments", p.editableApprovalArguments()))
	return append(edited, original...)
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

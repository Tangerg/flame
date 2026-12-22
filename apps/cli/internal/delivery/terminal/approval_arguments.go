package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/builtin"
)

func (p *interruptPrompts) openApprovalArgumentEditor() {
	if p.approval == nil || len(p.approval.EditablePaths) == 0 {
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
	p.setApprovalPreview()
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

type approvalPreview struct {
	sections             []toolSection
	command, replacement string
}

func (p *interruptPrompts) approvalPreview() approvalPreview {
	call := *p.approval.Tool
	proposal := invocationPreview(call.Builtin(), call.ArgumentsJSON)
	view := approvalPreview{sections: toolSections(call, proposal, fullToolDetail)}
	if call.Command != "" {
		view.command = shellCommandLabel(call.Command)
	}
	if p.approvalOverride == nil {
		return view
	}
	if view.command != "" {
		view.command = "Original" + format.Separator + view.command
	}
	for i := range view.sections {
		if view.sections[i].Title == argumentsSection {
			view.sections[i].Title = "Original arguments"
			continue
		}
		view.sections[i].Title = "Original" + format.Separator + view.sections[i].Title
	}
	var edited []toolSection
	if preview := invocationPreview(call.Builtin(), p.approvalOverride.JSON()); preview.Text != "" {
		if call.Builtin() == builtin.Shell {
			view.replacement = "Edited" + format.Separator + shellCommandLabel(preview.Text)
		}
		preview.Title = "Edited" + format.Separator + preview.Title
		edited = append(edited, preview)
	}
	edited = append(edited, jsonSection("Edited arguments", p.editableApprovalArguments()))
	view.sections = append(edited, view.sections...)
	return view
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

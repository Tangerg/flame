package terminal

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"maps"
	"slices"
	"strings"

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
		Description: "Change values in existing editable fields. Save to review the changes before deciding.",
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
	// sections is the whole request for the details reader. shown leaves out
	// what the dialog would only repeat.
	sections, shown      []toolSection
	command, replacement string
}

// unpreviewedArguments keeps in the dialog what the preview does not say, such
// as a background launch. Without a preview that is the whole request.
func unpreviewedArguments(name builtin.Name, arguments []byte, request toolSection) []toolSection {
	var named []string
	switch name {
	case builtin.Shell:
		named = []string{"command", "description"}
	case builtin.ApplyPatch:
		named = []string{"patch"}
	case builtin.Edit:
		named = []string{"path", "old_string", "new_string", "replace_all"}
	}
	var fields map[string]jsontext.Value
	if len(named) == 0 || invocationPreview(name, arguments).Text == "" || json.Unmarshal(arguments, &fields) != nil {
		return []toolSection{request}
	}
	var lines []string
	for _, field := range slices.Sorted(maps.Keys(fields)) {
		if !slices.Contains(named, field) {
			lines = append(lines, printableSource(field+": "+string(fields[field])))
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return []toolSection{{Title: "Other arguments", Style: toolSectionParagraph, Text: strings.Join(lines, "\n")}}
}

func (p *interruptPrompts) approvalPreview() approvalPreview {
	call := *p.approval.Tool
	proposal := invocationPreview(call.Builtin(), call.ArgumentsJSON)
	view := approvalPreview{sections: toolSections(call, proposal, fullToolDetail)}
	for _, section := range view.sections {
		switch section.Title {
		case requestSection:
		case argumentsSection:
			view.shown = append(view.shown, unpreviewedArguments(call.Builtin(), call.ArgumentsJSON, section)...)
		default:
			view.shown = append(view.shown, section)
		}
	}
	if call.Command != "" {
		view.command = shellCommandLabel(call.Command)
	}
	if p.approvalOverride == nil {
		return view
	}
	if view.command != "" {
		view.command = "Original" + format.Separator + view.command
	}
	for _, sections := range [][]toolSection{view.sections, view.shown} {
		for i := range sections {
			if sections[i].Title == argumentsSection {
				sections[i].Title = "Original arguments"
				continue
			}
			sections[i].Title = "Original" + format.Separator + sections[i].Title
		}
	}
	replacement := p.approvalOverride.JSON()
	var edited []toolSection
	if preview := invocationPreview(call.Builtin(), replacement); preview.Text != "" {
		if call.Builtin() == builtin.Shell {
			view.replacement = "Edited" + format.Separator + shellCommandLabel(preview.Text)
		}
		preview.Title = "Edited" + format.Separator + preview.Title
		edited = append(edited, preview)
	}
	arguments := jsonSection("Edited arguments", p.editableApprovalArguments())
	view.sections = slices.Concat(edited, []toolSection{arguments}, view.sections)
	for _, section := range unpreviewedArguments(call.Builtin(), replacement, arguments) {
		if section.Title != arguments.Title {
			section.Title = "Edited" + format.Separator + section.Title
		}
		edited = append(edited, section)
	}
	view.shown = append(edited, view.shown...)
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

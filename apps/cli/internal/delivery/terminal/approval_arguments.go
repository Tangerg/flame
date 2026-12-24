package terminal

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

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
	var timing string
	switch name {
	case builtin.Shell:
		named = []string{"command", "description"}
		var shell builtin.ShellArguments
		if json.Unmarshal(arguments, &shell) == nil {
			timing = shellTiming(shell)
			named = append(named, "timeout_millis", "run_in_background", "auto_background_after_seconds")
		}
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
	var sections []toolSection
	if timing != "" {
		sections = append(sections, toolSection{Style: toolSectionParagraph, Text: timing})
	}
	if len(lines) > 0 {
		sections = append(sections, toolSection{Title: "Other arguments", Style: toolSectionParagraph, Text: strings.Join(lines, "\n")})
	}
	return sections
}

func shellTiming(shell builtin.ShellArguments) string {
	var timing []string
	if shell.TimeoutMillis != nil {
		timing = append(timing, "Timeout "+configuredSeconds(shell.TimeoutMillis.Duration()))
	}
	if shell.RunInBackground {
		timing = append(timing, "Starts in the background")
	}
	if shell.AutoBackgroundAfterSeconds != nil {
		timing = append(timing, "Moves to the background after "+configuredSeconds(shell.AutoBackgroundAfterSeconds.Duration()))
	}
	return strings.Join(timing, format.Separator)
}

func configuredSeconds(limit time.Duration) string {
	return strconv.FormatFloat(limit.Seconds(), 'f', -1, 64) + "s"
}

func (p *interruptPrompts) approvalPreview() approvalPreview {
	call := *p.approval.Tool
	name := call.Builtin()
	original := toolSections(call, invocationPreview(name, call.ArgumentsJSON), fullToolDetail)
	view := approvalPreview{sections: original, shown: sheetSections(name, call.ArgumentsJSON, original)}
	if call.Command != "" {
		view.command = shellCommandLabel(call.Command)
	}
	if p.approvalOverride == nil {
		return view
	}
	if view.command != "" {
		view.command = originalRequest + format.Separator + view.command
	}
	replacement := p.approvalOverride.JSON()
	var edited []toolSection
	if preview := invocationPreview(name, replacement); preview.Text != "" {
		if name == builtin.Shell {
			view.replacement = editedRequest + format.Separator + shellCommandLabel(preview.Text)
		}
		edited = append(edited, preview)
	}
	edited = append(edited, jsonSection(argumentsSection, p.editableApprovalArguments()))
	view.sections = append(versionSections(editedRequest, edited), versionSections(originalRequest, original)...)
	view.shown = append(versionSections(editedRequest, sheetSections(name, replacement, edited)), versionSections(originalRequest, view.shown)...)
	return view
}

// sheetSections leaves out what the sheet would only repeat.
func sheetSections(name builtin.Name, arguments []byte, sections []toolSection) []toolSection {
	var shown []toolSection
	for _, section := range sections {
		switch section.Title {
		case requestSection:
		case argumentsSection:
			shown = append(shown, unpreviewedArguments(name, arguments, section)...)
		default:
			section.Title = sheetCaption(section.Title)
			shown = append(shown, section)
		}
	}
	return shown
}

// sheetCaption is what a section title says beyond the title of the sheet,
// which names the tool.
func sheetCaption(title string) string {
	for _, known := range []string{commandSection, patchSection, replaceSection} {
		if rest, ok := strings.CutPrefix(title, known); ok {
			return strings.TrimPrefix(rest, format.Separator)
		}
	}
	return title
}

const (
	originalRequest = "Original"
	editedRequest   = "Edited"
)

// versionSections tells the two versions of an edited request apart. How a
// command runs stays below it without a title.
func versionSections(version string, sections []toolSection) []toolSection {
	titled := slices.Clone(sections)
	for i, section := range titled {
		switch {
		case section.Title == argumentsSection:
			titled[i].Title = version + " arguments"
		case section.Title != "":
			titled[i].Title = version + format.Separator + section.Title
		case section.Style != toolSectionParagraph:
			titled[i].Title = version
		}
	}
	return titled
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

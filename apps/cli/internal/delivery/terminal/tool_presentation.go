package terminal

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
	"github.com/Tangerg/scope/tools/fs"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
)

const (
	contentSectionTitle = "Content"
	outputSectionTitle  = "Output"
)

// Indent reformats in place and may spend the caller's spare capacity, so the
// projection is cloned first.
func prettyJSON(encoded []byte) string {
	formatted := jsontext.Value(bytes.Clone(encoded))
	if err := formatted.Indent(jsontext.WithIndent("  ")); err != nil {
		return string(encoded)
	}
	return string(formatted)
}

const (
	commandSection   = "Command"
	patchSection     = "Requested patch"
	argumentsSection = "Proposed arguments"
	requestSection   = "Request"
	problemSection   = "Problem"
	reasonSection    = "Reason"
	resultSection    = "Result"
)

const (
	codeLanguageJSON  = "json"
	codeLanguageDiff  = "diff"
	codeLanguageBash  = "bash"
	codeLanguagePlain = "text"
)

func jsonSection(title, text string) toolSection {
	return toolSection{Title: title, Style: toolSectionCode, Language: codeLanguageJSON, Text: text}
}

type toolSectionStyle uint8

const (
	toolSectionCode toolSectionStyle = iota
	toolSectionChange
	toolSectionParagraph
	toolSectionSteps
	toolSectionMarkdown
	toolSectionTable
	toolSectionFacts
)

type toolSection struct {
	Title     string
	Style     toolSectionStyle
	Language  string
	Text      string
	Change    workspace.FileDiff
	Steps     []protocol.PlanStep
	Table     factTable
	Facts     []fact
	FirstLine int
	Links     bool
}

// heading keeps the size of a change beside the file it names.
func (s toolSection) heading(theme kit.Theme, style grid.Style) *kit.Paragraph {
	name, note, _ := strings.Cut(s.Title, format.Separator)
	line := text.Of(name, style)
	if note != "" {
		line = append(line, text.Span{Text: format.Separator + note, Style: theme.Muted})
	}
	if count := changeCount(theme, s.Change); len(count) > 0 {
		line = slices.Concat(line, text.Of("  ", grid.Style{}), count)
	}
	heading := &kit.Paragraph{}
	heading.SetText([]text.Line{line})
	return heading
}

func groupableTool(call conversation.ToolCall) bool {
	category := call.Builtin().Category()
	return category == builtin.CategoryRead || category == builtin.CategorySearch
}

func toolLabel(call conversation.ToolCall) string {
	category := call.Builtin().Category()
	switch category {
	case builtin.CategoryShell:
		if call.Summary != "" && call.Command != "" && call.Summary != call.Command && strings.Contains(call.Command, "\n") {
			return statusLineText(call.Summary)
		}
		primary := toolPrimary(call.Command, call.Summary)
		if primary == "" {
			return "Shell"
		}
		return shellCommandLabel(primary)
	case builtin.CategoryEdit:
		return joinActions(editActions(call))
	case builtin.CategoryRead, builtin.CategorySearch:
		return joinActions([]toolAction{lookup(call)})
	case builtin.CategoryTask:
		if call.Builtin() == builtin.AskUser {
			return "Question"
		}
		return toolPrimary(call.Summary, call.Name)
	default:
		return toolKindLabel(call.Name, strings.TrimSpace(call.Summary))
	}
}

// toolAction is one thing that a call does, such as reading a file.
type toolAction struct{ verb, object string }

func lookup(call conversation.ToolCall) toolAction {
	if call.Builtin().Category() == builtin.CategorySearch {
		return toolAction{"Search", toolPrimary(call.Query, call.Summary)}
	}
	path := toolPrimary(call.Path, call.Summary)
	if call.FirstLine > 1 {
		path += ":" + strconv.Itoa(call.FirstLine)
	}
	return toolAction{"Read", path}
}

func editActions(call conversation.ToolCall) []toolAction {
	changes := requestedChanges(call.Builtin(), call.ArgumentsJSON)
	if len(changes) == 0 || call.Builtin() == builtin.Edit {
		verb := "Edit"
		if replacesEveryMatch(call.Builtin(), call.ArgumentsJSON) {
			verb = "Replace every match in"
		}
		return []toolAction{{verb, toolPrimary(call.Path, call.Summary)}}
	}
	actions := make([]toolAction, len(changes))
	for i, change := range changes {
		action := toolAction{"Edit", text.Printable(change.Path)}
		switch change.Status {
		case protocol.ChangeAdded:
			action.verb = "Create"
		case protocol.ChangeDeleted:
			action.verb = "Delete"
		case protocol.ChangeRenamed:
			action = toolAction{"Rename", changeName(change.Change)}
		}
		actions[i] = action
	}
	if len(actions) > 1 && text.Width(joinActions(actions)) > listedActionColumns {
		return []toolAction{{"Edit", countedNoun(len(actions), "file")}}
	}
	return actions
}

// A few actions are listed by name. More of them give way to their number.
const listedActionColumns = 64

// joinActions repeats a verb only where it changes.
func joinActions(actions []toolAction) string {
	var listed strings.Builder
	for i, action := range actions {
		verb := action.verb
		if i > 0 {
			listed.WriteString(", ")
			if verb == actions[i-1].verb {
				verb = ""
			}
			verb = strings.ToLower(verb)
		}
		listed.WriteString(strings.TrimSpace(verb + " " + action.object))
	}
	return listed.String()
}

func shellPreviewText(command string) string {
	return strings.TrimLeft(command, " \t\r\n")
}

func shellCommandLabel(command string) string {
	first, _, multiline := strings.Cut(shellPreviewText(command), "\n")
	if multiline {
		first += " …"
	}
	return "$ " + first
}

// Previews describe the requested operation, never the current workspace. An
// unrecognized request is still inspectable as its original arguments.
func invocationPreview(name builtin.Name, arguments []byte) []toolSection {
	if changes := requestedChanges(name, arguments); len(changes) > 0 {
		sections := make([]toolSection, len(changes))
		for i, change := range changes {
			sections[i] = toolSection{Title: changeTitle(change.Change), Style: toolSectionChange, Change: change}
		}
		if replacesEveryMatch(name, arguments) {
			sections[0].Title += format.Separator + "every match"
		}
		return sections
	}
	switch name {
	case builtin.Shell:
		var request builtin.ShellArguments
		if json.Unmarshal(arguments, &request) == nil && request.Command != "" {
			title := commandSection
			if request.Description != "" && request.Description != request.Command {
				title += format.Separator + statusLineText(request.Description)
			}
			return []toolSection{{Title: title, Language: codeLanguageBash, Text: request.Command}}
		}
	case builtin.ApplyPatch:
		var request fs.ApplyPatchRequest
		if json.Unmarshal(arguments, &request) == nil && request.Patch != "" {
			return []toolSection{{Title: patchSection, Language: codeLanguageDiff, Text: request.Patch}}
		}
	case builtin.SetPlan:
		var proposal planworkflow.Proposal
		if json.Unmarshal(arguments, &proposal) == nil && len(proposal.Steps) > 0 {
			steps := make([]protocol.PlanStep, len(proposal.Steps))
			for i, step := range proposal.Steps {
				steps[i] = protocol.PlanStep{ID: step.ID, Description: step.Description, Status: protocol.PlanStatus(step.Status)}
			}
			return []toolSection{{Title: "Plan", Style: toolSectionSteps, Steps: steps}}
		}
	case builtin.DelegateTask:
		var task struct {
			Instructions string `json:"instructions"`
		}
		if json.Unmarshal(arguments, &task) == nil && task.Instructions != "" {
			return []toolSection{{Title: instructionSpeaker, Style: toolSectionParagraph, Text: task.Instructions}}
		}
	case builtin.ReportGoalOutcome:
		var outcome struct {
			Reason string `json:"reason"`
		}
		if json.Unmarshal(arguments, &outcome) == nil && outcome.Reason != "" {
			return []toolSection{{Title: reasonSection, Style: toolSectionParagraph, Text: outcome.Reason}}
		}
	}
	return nil
}

func toolOutputSection(call conversation.ToolCall) toolSection {
	switch call.Builtin() {
	case builtin.Glob, builtin.Grep:
		var result builtin.SearchResult
		if json.Unmarshal(call.ResultJSON, &result) == nil && result.Hits != nil {
			return searchOutput(result)
		}
	case builtin.ApplyPatch:
		var result builtin.PatchResult
		if json.Unmarshal(call.ResultJSON, &result) == nil && len(result.Changes) > 0 {
			var lines []string
			for _, change := range result.Changes {
				path := change.Path
				if change.From != "" {
					path = change.From + " → " + path
				}
				lines = append(lines, string(change.Status)+"  "+path)
			}
			return toolSection{Title: "Changed files", Text: strings.Join(lines, "\n")}
		}
	case builtin.DelegateTask, builtin.LoadSkill:
		return toolSection{Title: resultSection, Style: toolSectionMarkdown, Text: call.Output}
	}
	switch call.Builtin().Category() {
	case builtin.CategoryRead:
		return toolSection{
			Title: contentSectionTitle, Style: toolSectionCode, Language: filepath.Base(call.Path), Text: call.Output, FirstLine: call.FirstLine,
		}
	case builtin.CategorySearch:
		return toolSection{Title: "Matches", Style: toolSectionParagraph, Text: call.Output}
	case builtin.CategoryTask:
		return toolSection{Title: resultSection, Style: toolSectionParagraph, Text: call.Output}
	default:
		return toolSection{Title: outputSectionTitle, Style: toolSectionCode, Text: call.Output}
	}
}

func searchOutput(result builtin.SearchResult) toolSection {
	var lines []string
	for _, hit := range result.Hits {
		line := hit.Path
		if hit.LineNumber > 0 {
			line += ":" + strconv.Itoa(hit.LineNumber)
		}
		if hit.Snippet != "" {
			line += "  " + hit.Snippet
		}
		lines = append(lines, line)
	}
	title := countedNoun(len(result.Hits), "result")
	if result.Total != nil && *result.Total > len(result.Hits) {
		title += fmt.Sprintf(" of %d", *result.Total)
	}
	if result.Truncated || (result.Complete != nil && !*result.Complete) {
		title += format.Separator + "partial search"
	}
	if len(lines) == 0 {
		lines = append(lines, "No matches returned.")
	}
	return toolSection{Title: title, Text: strings.Join(lines, "\n")}
}

func requestMetadata(call conversation.ToolCall) []string {
	var metadata []string
	if call.Safety != "" {
		metadata = append(metadata, "safety   "+string(call.Safety))
	}
	if !call.StartedAt.IsZero() {
		metadata = append(metadata, "created  "+call.StartedAt.Format(time.RFC3339))
	}
	if !call.FinishedAt.IsZero() {
		metadata = append(metadata, "finished "+call.FinishedAt.Format(time.RFC3339))
	}
	if call.Duration > 0 {
		metadata = append(metadata, "total    "+format.Duration(call.Duration)+" (includes any approval wait)")
	}
	if page := call.OutputPage; page != nil {
		metadata = append(metadata, outputPageMetadata(*page)...)
	}
	return metadata
}

func outputPageMetadata(page builtin.CommandOutputPage) []string {
	metadata := []string{fmt.Sprintf("output   bytes [%d, %d)", page.Offset, page.NextOffset)}
	if page.ShellID != "" {
		metadata = append(metadata, "shell    "+page.ShellID)
	}
	if page.Status != "" {
		metadata = append(metadata, "process  "+page.Status)
	}
	if page.HasMore {
		metadata = append(metadata, "more output remains in the original shell")
	}
	if page.Dropped {
		metadata = append(metadata, "output recording failed; retained bytes are incomplete")
	}
	if page.Problem != "" {
		metadata = append(metadata, page.Problem)
	}
	return metadata
}

func toolRejected(call conversation.ToolCall) bool {
	return call.Problem != nil && call.Problem.Code == protocol.ProblemToolRejected
}

// toolDenied reports the user's own refusal. Runtime rejects a call by itself
// when it breaks a rule of its tool.
func toolDenied(call conversation.ToolCall) bool {
	return toolRejected(call) && call.Status == conversation.ToolCanceled
}

func rejectionSection(call conversation.ToolCall) toolSection {
	title, text := reasonSection, call.Problem.Message
	if toolDenied(call) {
		title, text = "Feedback", call.Feedback
	}
	return toolSection{Title: title, Style: toolSectionParagraph, Text: text}
}

func hasCommandOutput(call conversation.ToolCall) bool {
	// A rejected call started no process.
	return !toolRejected(call) && call.Builtin().ResultShape() == extension.ResultShapeCommand
}

// repeatsKnownResult reports a result the reader has already seen: the steps or
// changes just written, or a reply that the subagent's own entries hold.
func repeatsKnownResult(call conversation.ToolCall, detail toolDetail) bool {
	if call.Status != conversation.ToolOK {
		return false
	}
	switch call.Builtin() {
	case builtin.SetPlan, builtin.Edit, builtin.ApplyPatch:
		return detail != fullToolDetail
	case builtin.DelegateTask:
		return detail == inlineToolDetail
	default:
		return false
	}
}

func toolSections(call conversation.ToolCall, preview []toolSection, detail toolDetail) []toolSection {
	sections := slices.Clone(preview)
	rejected := toolRejected(call)
	answered := !rejected && strings.TrimSpace(call.Reply()) != ""
	var output toolSection
	if strings.TrimSpace(call.Output) != "" && !hasCommandOutput(call) && (len(preview) == 0 || !repeatsKnownResult(call, detail)) {
		output = toolOutputSection(call)
		sections = append(sections, output)
	}
	switch {
	case rejected && detail != fullToolDetail:
		if reason := rejectionSection(call); strings.TrimSpace(reason.Text) != "" {
			sections = append(sections, reason)
		}
	case call.Problem != nil && detail != fullToolDetail:
		title := problemSection
		if call.Status == conversation.ToolCanceled {
			title = reasonSection
		}
		sections = append(sections, toolSection{Title: title, Style: toolSectionParagraph, Text: call.Reply()})
	case call.Problem != nil:
		encoded, err := json.Marshal(call.Problem, json.Deterministic(true))
		if err != nil {
			encoded = []byte(failure.String(call.Problem))
		}
		sections = append(sections, jsonSection(problemSection, prettyJSON(encoded)))
	}
	if detail == fullToolDetail || (len(preview) == 0 && !answered) {
		if call.ArgumentsText != "" {
			sections = append(sections, toolSection{Title: argumentsSection, Style: toolSectionCode, Text: call.ArgumentsText})
		} else if len(call.ArgumentsJSON) != 0 {
			sections = append(sections, jsonSection(argumentsSection, prettyJSON(call.ArgumentsJSON)))
		}
	}
	if detail == fullToolDetail {
		if metadata := requestMetadata(call); len(metadata) > 0 {
			sections = append(sections, toolSection{Title: requestSection, Style: toolSectionCode, Text: strings.Join(metadata, "\n")})
		}
	}
	if len(call.ResultJSON) != 0 && (detail == fullToolDetail || !answered && !rejected && !hasCommandOutput(call)) {
		raw := prettyJSON(call.ResultJSON)
		if output.Text != raw {
			sections = append(sections, jsonSection(resultSection, raw))
		}
	}
	return sections
}

func toolPrimary(specific, fallback string) string {
	if specific = strings.TrimSpace(specific); specific != "" {
		return specific
	}
	return strings.TrimSpace(fallback)
}

func toolKindLabel(kind, primary string) string {
	if primary == "" || primary == kind {
		return kind
	}
	return kind + format.Separator + primary
}

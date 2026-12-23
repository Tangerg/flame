package terminal

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/scope/tools/fs"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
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
	argumentsSection = "Proposed arguments"
	requestSection   = "Request"
	problemSection   = "Problem"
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
	toolSectionDiffRows
	toolSectionParagraph
)

type toolSection struct {
	Title     string
	Style     toolSectionStyle
	Language  string
	Text      string
	Rows      []protocol.DiffRow
	FirstLine int
	Links     bool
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
	case builtin.CategoryEdit, builtin.CategoryRead:
		path := toolPrimary(call.Path, call.Summary)
		if call.FirstLine > 1 {
			path += ":" + strconv.Itoa(call.FirstLine)
		}
		return strings.TrimSpace(toolVerb(category) + " " + path)
	case builtin.CategorySearch:
		return strings.TrimSpace(toolVerb(category) + " " + toolPrimary(call.Query, call.Summary))
	case builtin.CategoryTask:
		return toolPrimary(call.Summary, call.Name)
	default:
		return toolKindLabel(call.Name, strings.TrimSpace(call.Summary))
	}
}

func toolVerb(category builtin.ToolCategory) string {
	switch category {
	case builtin.CategoryEdit:
		return "Edit"
	case builtin.CategoryRead:
		return "Read"
	case builtin.CategorySearch:
		return "Search"
	default:
		return ""
	}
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
func invocationPreview(name builtin.Name, arguments []byte) toolSection {
	switch name {
	case builtin.Shell:
		var request builtin.ShellArguments
		if json.Unmarshal(arguments, &request) == nil && request.Command != "" {
			title := "Command"
			if request.Description != "" && request.Description != request.Command {
				title += format.Separator + statusLineText(request.Description)
			}
			return toolSection{Title: title, Language: codeLanguageBash, Text: request.Command}
		}
	case builtin.ApplyPatch:
		var request fs.ApplyPatchRequest
		if json.Unmarshal(arguments, &request) == nil && request.Patch != "" {
			return toolSection{Title: "Requested patch", Language: codeLanguageDiff, Text: request.Patch}
		}
	case builtin.Edit:
		var request fs.EditRequest
		if json.Unmarshal(arguments, &request) == nil && request.Path != "" && request.OldString != request.NewString {
			title := "Replace once"
			if request.ReplaceAll {
				title = "Replace all"
			}
			return toolSection{
				Title: title + format.Separator + text.Printable(request.Path), Language: codeLanguageDiff,
				Text: replacementText(request.OldString, request.NewString),
			}
		}
	}
	return toolSection{}
}

func replacementText(before, after string) string {
	var lines []string
	for line := range strings.Lines(before) {
		lines = append(lines, "-"+strings.TrimSuffix(line, "\n"))
	}
	for line := range strings.Lines(after) {
		lines = append(lines, "+"+strings.TrimSuffix(line, "\n"))
	}
	oldNewline, newNewline := strings.HasSuffix(before, "\n"), strings.HasSuffix(after, "\n")
	switch {
	case oldNewline && !newNewline:
		lines = append(lines, "\\ Removed trailing newline")
	case !oldNewline && newNewline:
		lines = append(lines, "\\ Added trailing newline")
	}
	return strings.Join(lines, "\n")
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
	return metadata
}

func toolRejected(call conversation.ToolCall) bool {
	return call.Problem != nil && call.Problem.Code == protocol.ProblemToolRejected
}

func rejectionSection(call conversation.ToolCall) toolSection {
	title := "Reason"
	if call.Status == conversation.ToolCanceled {
		title = "Feedback"
	}
	return toolSection{Title: title, Style: toolSectionParagraph, Text: call.Problem.Message}
}

func hasCommandOutput(call conversation.ToolCall) bool {
	// A rejected call can carry feedback in Output even though no process ran.
	return !toolRejected(call) && call.Builtin().ResultShape() == extension.ResultShapeCommand
}

func toolSections(call conversation.ToolCall, preview toolSection, detail toolDetail) []toolSection {
	var sections []toolSection
	if preview.Text != "" {
		sections = append(sections, preview)
	}
	rejected := toolRejected(call)
	hasOutput := !rejected && strings.TrimSpace(call.Output) != ""
	var output toolSection
	if hasOutput && !hasCommandOutput(call) {
		output = toolOutputSection(call)
		sections = append(sections, output)
	}
	switch {
	case rejected && detail == inlineToolDetail:
		if reason := rejectionSection(call); strings.TrimSpace(reason.Text) != "" {
			sections = append(sections, reason)
		}
	case call.Problem != nil && detail == inlineToolDetail:
		sections = append(sections, toolSection{Title: problemSection, Style: toolSectionParagraph, Text: failure.String(call.Problem)})
	case call.Problem != nil:
		encoded, err := json.Marshal(call.Problem, json.Deterministic(true))
		if err != nil {
			encoded = []byte(failure.String(call.Problem))
		}
		sections = append(sections, jsonSection(problemSection, prettyJSON(encoded)))
	}
	if detail == fullToolDetail || (preview.Text == "" && !hasOutput) {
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
	if len(call.ResultJSON) != 0 && (detail == fullToolDetail || !hasOutput && !rejected && !hasCommandOutput(call)) {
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

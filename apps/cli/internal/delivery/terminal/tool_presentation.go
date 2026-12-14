package terminal

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"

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
	argumentsSection = "Arguments"
	resultSection    = "Result"
)

const (
	codeLanguageJSON  = "json"
	codeLanguageDiff  = "diff"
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
		primary := toolPrimary(call.Command, call.Summary)
		if primary == "" {
			return string(category)
		}
		return "$ " + primary
	case builtin.CategoryEdit, builtin.CategoryRead:
		return toolKindLabel(string(category), toolPrimary(call.Path, call.Summary))
	case builtin.CategorySearch:
		return toolKindLabel(string(category), toolPrimary(call.Query, call.Summary))
	case builtin.CategoryTask:
		return toolKindLabel(string(category), toolPrimary(call.Summary, call.Name))
	default:
		return toolKindLabel(call.Name, strings.TrimSpace(call.Summary))
	}
}

func toolOutputSection(call conversation.ToolCall) toolSection {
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

func executionMetadata(call conversation.ToolCall) []string {
	var metadata []string
	if call.Safety != "" {
		metadata = append(metadata, "safety   "+string(call.Safety))
	}
	if !call.StartedAt.IsZero() {
		metadata = append(metadata, "started  "+call.StartedAt.Format(time.RFC3339))
	}
	if !call.FinishedAt.IsZero() {
		metadata = append(metadata, "finished "+call.FinishedAt.Format(time.RFC3339))
	}
	if page := call.OutputPage; page != nil {
		metadata = append(metadata, outputPageMetadata(*page)...)
	}
	return metadata
}

func outputPageMetadata(page builtin.CommandOutputPage) []string {
	metadata := []string{fmt.Sprintf("output bytes [%d, %d)", page.Offset, page.NextOffset)}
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

func toolSections(call conversation.ToolCall, detail toolDetail) []toolSection {
	var sections []toolSection
	if metadata := executionMetadata(call); len(metadata) > 0 {
		sections = append(sections, toolSection{
			Title: "Execution", Style: toolSectionCode, Text: strings.Join(metadata, "\n"),
		})
	}
	if call.ArgumentsText != "" {
		sections = append(sections, toolSection{Title: argumentsSection, Style: toolSectionCode, Text: call.ArgumentsText})
	} else if len(call.ArgumentsJSON) != 0 {
		sections = append(sections, jsonSection(argumentsSection, prettyJSON(call.ArgumentsJSON)))
	}
	hasOutput := strings.TrimSpace(call.Output) != ""
	var raw string
	if len(call.ResultJSON) != 0 && (detail == fullToolDetail || !hasOutput) {
		raw = prettyJSON(call.ResultJSON)
	}
	if hasOutput && call.Output != raw {
		sections = append(sections, toolOutputSection(call))
	}
	if raw != "" {
		sections = append(sections, jsonSection(resultSection, raw))
	}
	if call.Problem != nil {
		encoded, err := json.Marshal(call.Problem, json.Deterministic(true))
		if err != nil {
			encoded = []byte(failure.String(call.Problem))
		}
		sections = append(sections, jsonSection("Problem", prettyJSON(encoded)))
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

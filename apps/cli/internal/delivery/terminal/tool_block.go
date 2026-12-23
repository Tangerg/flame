package terminal

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	maxToolDetailLines = 200
	toolContentInset   = 2
)

type toolRow struct {
	call             conversation.ToolCall
	invocation       toolSection
	log              *shellLog
	awaitingApproval bool
	label            string
	sections         []toolSection
	body             kit.Stack
}

func (r *toolRow) expandable() bool {
	return r.call.Status == conversation.ToolRunning || len(r.sections) > 0 || (r.log != nil && r.call.Output != "")
}

type toolBlock struct {
	theme    kit.Theme
	glyphs   kit.Glyphs
	syntax   highlight.Renderer
	rows     []toolRow
	expanded bool
	onChange func()
}

var (
	_ grid.Drawable  = (*toolBlock)(nil)
	_ text.Projector = (*toolBlock)(nil)
	_ readerTarget   = (*toolBlock)(nil)
)

func newToolBlock(p blockPresentation, call conversation.ToolCall) *toolBlock {
	t := &toolBlock{theme: p.Theme, glyphs: p.Glyphs, syntax: p.Syntax}
	t.add(call)
	return t
}

func (t *toolBlock) add(call conversation.ToolCall) int {
	index := len(t.rows)
	t.rows = append(t.rows, toolRow{})
	t.update(index, call)
	return index
}

func (t *toolBlock) update(index int, call conversation.ToolCall) {
	row := &t.rows[index]
	row.call = call.Clone()
	row.invocation = invocationPreview(call.Builtin(), call.ArgumentsJSON)
	// Runtime keeps the proposal as evidence. Only its target reflects an approved edit.
	if call.Builtin() == builtin.Shell && row.invocation.Text != "" && call.Command != "" && call.Command != row.invocation.Text {
		row.call.Summary = ""
		row.invocation = toolSection{Title: "Reviewed command", Language: codeLanguageBash, Text: call.Command}
	}
	row.log = nil
	if hasCommandOutput(call) {
		row.log = &shellLog{decoder: text.Decoder{Base: t.theme.Text}}
		row.log.append(call.Output, call.Status != conversation.ToolRunning)
	}
	row.label = text.Printable(toolLabel(row.call))
	t.refresh(row)
}

func (t *toolBlock) appendOutput(index int, chunk string) {
	if chunk == "" {
		return
	}
	row := &t.rows[index]
	if row.log != nil {
		row.log.append(chunk, false)
	} else {
		row.call.Output += chunk
	}
	t.refresh(row)
}

func (t *toolBlock) refresh(row *toolRow) {
	row.sections = toolSections(row.call, row.invocation, inlineToolDetail)
	row.body = nil
	if t.onChange != nil {
		t.onChange()
	}
}

func (t *toolBlock) running() bool {
	for i := range t.rows {
		if t.rows[i].call.Status == conversation.ToolRunning {
			return true
		}
	}
	return false
}

func (t *toolBlock) expandable() bool {
	for i := range t.rows {
		if t.rows[i].expandable() {
			return true
		}
	}
	return false
}

func (t *toolBlock) showingDetails() bool { return t.expanded && t.expandable() }

func (t *toolBlock) HeightForWidth(width int) int { return t.view().HeightForWidth(width) }
func (t *toolBlock) Draw(view grid.View)          { t.view().Draw(view) }
func (t *toolBlock) Rows(width int) []text.Row    { return t.view().Rows(width) }

func (t *toolBlock) view() kit.Stack {
	if len(t.rows) == 1 {
		return t.rowView(&t.rows[0], t.expanded)
	}
	var details kit.Stack
	if t.showingDetails() {
		for i := range t.rows {
			details = append(details, t.rowView(&t.rows[i], true)...)
		}
	}
	header := t.groupHeader()
	if !t.expanded {
		first, last := t.rows[0].label, t.rows[len(t.rows)-1].label
		header.label += format.Separator + first
		if first != last {
			header.label += "  " + t.glyphs.Ellipsis + "  " + last
		}
		for i := range t.rows {
			if t.rows[i].call.Status == conversation.ToolError {
				header.preview = t.preview(&t.rows[i])
				break
			}
		}
	}
	return t.section(header, details, t.expanded)
}

func (t *toolBlock) rowView(row *toolRow, open bool) kit.Stack {
	if open && row.expandable() && row.body == nil {
		row.body = renderToolSections(blockPresentation{Theme: t.theme, Glyphs: t.glyphs, Syntax: t.syntax}, row.sections, inlineToolDetail)
		if lines := row.log.snapshot(); len(lines) > 0 {
			lines = truncateLines(lines, func(label string) text.Line { return text.Of(label, t.theme.Subtle) })
			row.body = append(row.body, kit.Label{Text: outputSectionTitle, Style: t.theme.Muted, Ellipsis: t.glyphs.Ellipsis}, kit.NewCode(lines))
		}
	}
	header := t.rowHeader(row)
	if len(t.rows) > 1 {
		return kit.Stack{t.summary(header), kit.Indent{Body: row.body, Left: toolContentInset}, kit.Gap(1)}
	}
	if !open {
		header.preview = t.preview(row)
	} else if row.call.Builtin() == builtin.Shell && row.call.Command != "" {
		header.label = toolKindLabel(row.call.Name, statusLineText(row.call.Summary))
	}
	return t.section(header, row.body, open)
}

func (t *toolBlock) preview(row *toolRow) kit.Stack {
	call := row.call
	if toolRejected(call) {
		reason := rejectionSection(call)
		if strings.TrimSpace(reason.Text) == "" {
			return nil
		}
		return kit.Stack{kit.Label{Text: reason.Title + format.Separator + statusLineText(reason.Text), Style: t.theme.Warning, Ellipsis: t.glyphs.Ellipsis}}
	}
	if call.Problem != nil {
		return kit.Stack{kit.Label{Text: statusLineText(failure.String(call.Problem)), Style: t.theme.Danger, Ellipsis: t.glyphs.Ellipsis}}
	}
	if call.Status == conversation.ToolOK && call.Builtin().Category() != builtin.CategoryShell {
		return nil
	}
	lines := row.log.snapshot()
	if row.log == nil {
		for line := range text.LogicalLines(strings.TrimRight(call.Output, "\r\n")) {
			lines = append(lines, text.Of(text.Printable(line), t.theme.Muted))
		}
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1].String()) == "" {
		lines = lines[:len(lines)-1]
	}
	previewRows := 3
	if call.Status == conversation.ToolRunning {
		previewRows = 5
	}
	var preview kit.Stack
	if hidden := len(lines) - previewRows; hidden > 0 {
		label := t.glyphs.Ellipsis + " " + countedNoun(hidden, "earlier line")
		preview = append(preview, kit.Label{Text: label, Style: t.theme.Subtle, Ellipsis: t.glyphs.Ellipsis})
		lines = lines[hidden:]
	}
	for _, line := range lines {
		preview = append(preview, kit.Split{Start: line, Ellipsis: t.glyphs.Ellipsis})
	}
	return preview
}

func (t *toolBlock) summary(header toolHeader) kit.Split {
	return kit.Split{Start: text.Of(header.label, t.theme.Strong), End: text.Of(header.status, header.style), Gap: 2, Ellipsis: t.glyphs.Ellipsis}
}

func (t *toolBlock) section(header toolHeader, details kit.Stack, open bool) kit.Stack {
	disclosure := kit.Disclosure{Theme: t.theme, Glyphs: t.glyphs, Summary: t.summary(header), Open: open}
	if header.expandable {
		if details == nil {
			details = kit.Stack{}
		}
		disclosure.Details = details
	}
	body := kit.Stack{disclosure}
	if len(header.preview) > 0 {
		body = append(body, kit.Indent{Body: header.preview, Left: toolContentInset})
	}
	return append(body, kit.Gap(1))
}

type toolHeader struct {
	label, status string
	preview       kit.Stack
	style         grid.Style
	expandable    bool
}

func (t *toolBlock) rowHeader(row *toolRow) toolHeader {
	var status string
	statusStyle := t.theme.Muted
	switch row.call.Status {
	case conversation.ToolRunning:
		status = t.glyphs.Marker + " running"
		statusStyle = t.theme.Info
		if row.awaitingApproval {
			status, statusStyle = t.glyphs.Free+" awaiting approval", t.theme.Warning
		}
	case conversation.ToolOK:
		status = t.glyphs.Taken + " done"
		statusStyle = t.theme.Success
	case conversation.ToolError:
		status = t.glyphs.Marker + " error"
		if toolRejected(row.call) {
			status = t.glyphs.Marker + " rejected"
		}
		statusStyle = t.theme.Danger
	case conversation.ToolCanceled:
		status = t.glyphs.Bullet + " canceled"
		if toolRejected(row.call) {
			status = t.glyphs.Bullet + " denied"
		}
		statusStyle = t.theme.Warning
	default:
		status = string(row.call.Status)
	}
	if row.call.ExitCode != nil && *row.call.ExitCode != 0 {
		status, statusStyle = t.glyphs.Marker+" exit "+strconv.Itoa(*row.call.ExitCode), t.theme.Danger
	}
	if page := row.call.OutputPage; page != nil {
		if row.call.Status == conversation.ToolOK && page.ShellID != "" && page.Status != "" && row.call.ExitCode == nil {
			status, statusStyle = statusLineText(page.Status), t.theme.Info
			if row.call.Builtin() == builtin.Shell {
				status = "background"
			}
		}
		switch {
		case page.Dropped:
			status, statusStyle = "incomplete · "+status, t.theme.Warning
		case page.HasMore:
			status = "more output · " + status
		}
		if page.ShellID != "" && (page.HasMore || row.call.ExitCode == nil) {
			status += " · /shells"
		}
	}
	return toolHeader{label: row.label, status: strings.TrimSpace(status), style: statusStyle, expandable: row.expandable()}
}

func (t *toolBlock) groupHeader() toolHeader {
	label := fmt.Sprintf("%d resource operations", len(t.rows))
	running, failed, canceled, waiting := 0, 0, 0, 0
	for i := range t.rows {
		switch t.rows[i].call.Status {
		case conversation.ToolRunning:
			if t.rows[i].awaitingApproval {
				waiting++
			} else {
				running++
			}
		case conversation.ToolError:
			failed++
		case conversation.ToolCanceled:
			canceled++
		case conversation.ToolOK:
		}
	}
	style := t.theme.Success
	var states []string
	if running > 0 {
		states, style = append(states, fmt.Sprintf("%d running", running)), t.theme.Info
	}
	if waiting > 0 {
		states, style = append(states, fmt.Sprintf("%d awaiting approval", waiting)), t.theme.Warning
	}
	if canceled > 0 {
		states, style = append(states, fmt.Sprintf("%d canceled", canceled)), t.theme.Warning
	}
	if failed > 0 {
		states, style = append(states, countedNoun(failed, "error")), t.theme.Danger
	}
	if done := len(t.rows) - running - waiting - canceled - failed; done > 0 {
		states = append(states, fmt.Sprintf("%d done", done))
	}
	status := strings.Join(states, format.Separator)
	return toolHeader{label: label, status: status, style: style, expandable: t.expandable()}
}

func (t *toolBlock) hasLog() bool {
	return len(t.rows) == 1 && t.rows[0].log != nil
}

func (t *toolBlock) retainedCommand() *conversation.ToolCall {
	if !t.hasLog() {
		return nil
	}
	call := &t.rows[0].call
	if call.Builtin() != builtin.Shell || call.OutputPage == nil || call.OutputPage.ShellID == "" {
		return nil
	}
	return call
}

func (t *toolBlock) logDocument() readerDocument {
	row := &t.rows[0]
	header := t.rowHeader(row)
	if row.call.Command != "" && row.call.Summary != "" {
		header.label = statusLineText(row.call.Summary)
	}
	document := row.log.document(t.theme, header.label, header.status, t.running())
	document.alternate = "details"
	return document
}

func (t *toolBlock) readerDocument() readerDocument {
	if len(t.rows) == 1 {
		row := &t.rows[0]
		header := t.rowHeader(row)
		document := readerDocument{Title: header.label, Detail: header.status, Sections: toolSections(row.call, row.invocation, fullToolDetail)}
		if t.hasLog() {
			document.alternate = "output"
		}
		return document
	}
	group := t.groupHeader()
	document := readerDocument{Title: group.label, Detail: group.status}
	for index := range t.rows {
		row := &t.rows[index]
		header := t.rowHeader(row)
		prefix := fmt.Sprintf("%d. %s", index+1, header.label)
		document.Sections = append(document.Sections, toolSection{
			Title: prefix, Style: toolSectionParagraph, Text: header.status,
		})
		for _, section := range toolSections(row.call, row.invocation, fullToolDetail) {
			section.Title = prefix + format.Separator + section.Title
			document.Sections = append(document.Sections, section)
		}
	}
	return document
}

// The transcript shows a bounded inline detail; the reader and approval dialog show all of it.
type toolDetail int

const (
	fullToolDetail toolDetail = iota
	inlineToolDetail
)

func renderToolSections(p blockPresentation, sections []toolSection, detail toolDetail) []grid.Drawable {
	blocks := make([]grid.Drawable, 0, len(sections))
	for _, section := range sections {
		if section.Style == toolSectionDiffRows {
			blocks = append(blocks, renderDiffRows(p.Theme, section.Rows))
			continue
		}
		value := section.Text
		var truncated bool
		if detail == inlineToolDetail {
			value, truncated = truncateToolDetail(value)
		}
		if strings.TrimSpace(value) == "" {
			continue
		}
		if detail == inlineToolDetail && section.Title != contentSectionTitle && section.Language != codeLanguageBash {
			blocks = append(blocks, kit.Label{Text: section.Title, Style: p.Theme.Muted, Ellipsis: p.Glyphs.Ellipsis})
		}
		switch section.Style {
		case toolSectionParagraph:
			paragraph := kit.NewParagraph(value, p.Theme.Text)
			paragraph.SetLinks(kit.LinkConfig{Enabled: section.Links})
			blocks = append(blocks, paragraph)
		case toolSectionCode:
			code := kit.NewCode(sectionLines(p, section, detail, value))
			if section.FirstLine > 0 && !truncated {
				code.Gutter = kit.LineNumbers{First: section.FirstLine, Style: p.Theme.Subtle, Separator: p.Glyphs.Vertical.String()}
			}
			blocks = append(blocks, code)
		case toolSectionDiffRows:
		}
	}
	return blocks
}

func sectionLines(p blockPresentation, section toolSection, detail toolDetail, value string) []text.Line {
	if section.Language != "" && section.Language != codeLanguagePlain && (detail == fullToolDetail || section.FirstLine == 0) {
		return p.Syntax.Lines(section.Language, value)
	}
	var lines []text.Line
	for line := range text.LogicalLines(value) {
		lines = append(lines, text.Of(line, p.Theme.Text))
	}
	return lines
}

func truncateToolDetail(value string) (string, bool) {
	value = strings.TrimRight(value, "\n")
	if strings.Count(value, "\n") < maxToolDetailLines {
		return value, false
	}
	lines := truncateLines(strings.Split(value, "\n"), func(label string) string { return label })
	return strings.Join(lines, "\n"), true
}

func truncateLines[T any](lines []T, omission func(string) T) []T {
	if len(lines) <= maxToolDetailLines {
		return lines
	}
	head, tail := 140, 40
	omitted := len(lines) - head - tail
	kept := slices.Clone(lines[:head])
	kept = append(kept, omission("… "+strconv.Itoa(omitted)+" lines omitted …"))
	kept = append(kept, lines[len(lines)-tail:]...)
	return kept
}

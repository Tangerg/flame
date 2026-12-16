package terminal

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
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
	call     conversation.ToolCall
	label    string
	sections []toolSection
	body     []grid.Drawable
}

func (r *toolRow) expandable() bool {
	return r.call.Status == conversation.ToolRunning || len(r.sections) > 0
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
	row.label = toolLabel(row.call)
	t.refresh(row)
}

func (t *toolBlock) appendOutput(index int, chunk string) {
	if chunk == "" {
		return
	}
	row := &t.rows[index]
	row.call.Output += chunk
	t.refresh(row)
}

func (t *toolBlock) refresh(row *toolRow) {
	row.sections = toolSections(row.call, inlineToolDetail)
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
			details = append(details, t.rowView(&t.rows[i], true))
		}
	}
	header := t.groupHeader()
	if !t.expanded {
		first, last := t.rows[0].label, t.rows[len(t.rows)-1].label
		header.label += format.Separator + statusLineText(first)
		if first != last {
			header.label += "  " + t.glyphs.Ellipsis + "  " + statusLineText(last)
		}
		for i := range t.rows {
			if call := t.rows[i].call; call.Status == conversation.ToolError {
				header.preview = toolPreview(call)
				break
			}
		}
	}
	return t.section(header, details, t.expanded)
}

func (t *toolBlock) rowView(row *toolRow, open bool) kit.Stack {
	if open && row.expandable() && row.body == nil {
		row.body = renderToolSections(blockPresentation{Theme: t.theme, Glyphs: t.glyphs, Syntax: t.syntax}, row.sections, inlineToolDetail)
	}
	header := t.rowHeader(row)
	if !open {
		header.preview = toolPreview(row.call)
	}
	return t.section(header, row.body, open)
}

func toolPreview(call conversation.ToolCall) string {
	if call.Status == conversation.ToolError && call.Problem != nil {
		return statusLineText(failure.String(call.Problem))
	}
	if call.Status != conversation.ToolRunning && call.Status != conversation.ToolError && (call.ExitCode == nil || *call.ExitCode == 0) {
		return ""
	}
	output := strings.TrimSpace(call.Output)
	return statusLineText(output[strings.LastIndexAny(output, "\n\r")+1:])
}

func (t *toolBlock) section(header toolHeader, details kit.Stack, open bool) kit.Stack {
	summary := kit.Split{Start: text.Of(header.label, t.theme.Text), End: text.Of(header.status, header.style), Ellipsis: t.glyphs.Ellipsis}
	disclosure := kit.Disclosure{Theme: t.theme, Glyphs: t.glyphs, Summary: summary, Open: open}
	if header.expandable {
		if details == nil {
			details = kit.Stack{}
		}
		disclosure.Details = details
	}
	body := kit.Stack{disclosure}
	if header.preview != "" {
		line := kit.Label{Text: header.preview, Style: t.theme.Muted, Ellipsis: t.glyphs.Ellipsis}
		body = append(body, kit.Indent{Body: line, Left: toolContentInset})
	}
	return kit.Stack{kit.Indent{Body: body, Left: toolContentInset, Rule: t.glyphs.Vertical, RuleStyle: header.style}, kit.Gap(1)}
}

type toolHeader struct {
	label, status, preview string
	style                  grid.Style
	expandable             bool
}

func (t *toolBlock) rowHeader(row *toolRow) toolHeader {
	var status string
	statusStyle := t.theme.Muted
	switch row.call.Status {
	case conversation.ToolRunning:
		status = t.glyphs.Marker + " running"
		statusStyle = t.theme.Info
	case conversation.ToolOK:
		status = t.glyphs.Taken + " done"
		statusStyle = t.theme.Success
	case conversation.ToolError:
		status = t.glyphs.Taken + " error"
		statusStyle = t.theme.Danger
	case conversation.ToolCanceled:
		status = t.glyphs.Bullet + " canceled"
		statusStyle = t.theme.Warning
	default:
		status = string(row.call.Status)
	}
	if row.call.ExitCode != nil && *row.call.ExitCode != 0 {
		status += " exit " + strconv.Itoa(*row.call.ExitCode)
	}
	if row.call.Duration > 0 {
		status += " " + format.Duration(row.call.Duration)
	}
	return toolHeader{label: row.label, status: strings.TrimSpace(status), style: statusStyle, expandable: row.expandable()}
}

func (t *toolBlock) groupHeader() toolHeader {
	var status string
	label := fmt.Sprintf("%d resource operations", len(t.rows))
	running, failed, canceled := 0, 0, 0
	for i := range t.rows {
		switch t.rows[i].call.Status {
		case conversation.ToolRunning:
			running++
		case conversation.ToolError:
			failed++
		case conversation.ToolCanceled:
			canceled++
		case conversation.ToolOK:
		}
	}
	style := t.theme.Success
	switch {
	case failed > 0:
		status, style = countedNoun(failed, "error"), t.theme.Danger
	case running > 0:
		status, style = fmt.Sprintf("%d running", running), t.theme.Info
	case canceled > 0:
		status, style = fmt.Sprintf("%d canceled", canceled), t.theme.Warning
	default:
		status = fmt.Sprintf("%d done", len(t.rows))
	}
	return toolHeader{label: label, status: status, style: style, expandable: t.expandable()}
}

func (t *toolBlock) readerDocument() readerDocument {
	if len(t.rows) == 1 {
		row := &t.rows[0]
		header := t.rowHeader(row)
		return readerDocument{Title: header.label, Detail: header.status, Sections: toolSections(row.call, fullToolDetail)}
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
		for _, section := range toolSections(row.call, fullToolDetail) {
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
	lines := strings.Split(value, "\n")
	head, tail := 140, 40
	omitted := len(lines) - head - tail
	kept := slices.Clone(lines[:head])
	kept = append(kept, "… "+strconv.Itoa(omitted)+" lines omitted …")
	kept = append(kept, lines[len(lines)-tail:]...)
	return strings.Join(kept, "\n"), true
}

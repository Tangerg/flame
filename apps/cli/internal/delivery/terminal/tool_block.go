package terminal

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"

	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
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

func (t *toolBlock) HeightForWidth(width int) int {
	if len(t.rows) == 1 {
		return t.rowHeight(&t.rows[0], width, t.expanded)
	}
	height := 2
	if t.showingDetails() {
		for i := range t.rows {
			height = layout.Sum(height, t.rowHeight(&t.rows[i], max(width-toolContentInset, 1), true))
		}
	}
	return height
}

func (t *toolBlock) rowHeight(row *toolRow, width int, expanded bool) int {
	height := 2
	if expanded {
		for _, block := range t.detailBlocks(row) {
			height = layout.Sum(height, block.HeightForWidth(max(width-toolContentInset, 1)))
		}
	}
	return height
}

func (t *toolBlock) detailBlocks(row *toolRow) []grid.Drawable {
	if row.body == nil {
		row.body = renderToolSections(blockPresentation{Theme: t.theme, Glyphs: t.glyphs, Syntax: t.syntax}, row.sections, inlineToolDetail)
	}
	return row.body
}

func (t *toolBlock) Draw(view grid.View) {
	if len(t.rows) == 1 {
		t.drawRow(view, &t.rows[0], t.expanded)
		return
	}
	width, height := view.Size()
	if width <= 0 || height <= 0 {
		return
	}
	t.drawHeader(view, t.groupHeader(), t.HeightForWidth(width), t.expanded)
	if !t.showingDetails() {
		return
	}
	y, childWidth := 1, max(width-toolContentInset, 1)
	for i := range t.rows {
		if y >= height {
			return
		}
		row := &t.rows[i]
		rows := t.rowHeight(row, childWidth, true)
		t.drawRow(view.Sub(grid.Area(toolContentInset, y, childWidth, min(rows, height-y))), row, true)
		y += rows
	}
}

func (t *toolBlock) drawRow(view grid.View, row *toolRow, expanded bool) {
	width, height := view.Size()
	if width <= 0 || height <= 0 {
		return
	}
	t.drawHeader(view, t.rowHeader(row), t.rowHeight(row, width, expanded), expanded)
	if !expanded || width <= toolContentInset {
		return
	}
	y, bodyWidth := 1, width-toolContentInset
	for _, block := range t.detailBlocks(row) {
		if y >= height {
			return
		}
		rows := block.HeightForWidth(bodyWidth)
		block.Draw(view.Sub(grid.Area(toolContentInset, y, bodyWidth, min(rows, height-y))))
		y += rows
	}
}

type toolHeader struct {
	label, status string
	style         grid.Style
	expandable    bool
}

func (t *toolBlock) toggle(header toolHeader, expanded bool) string {
	if !header.expandable {
		return t.glyphs.Bullet
	}
	if expanded {
		return t.glyphs.Expanded
	}
	return t.glyphs.Collapsed
}

func (t *toolBlock) drawHeader(view grid.View, header toolHeader, rows int, expanded bool) {
	width, height := view.Size()
	for row := range min(rows-1, height) {
		view.Text(0, row, t.glyphs.Vertical.String(), header.style)
	}
	if width <= toolContentInset {
		return
	}
	toggle := t.toggle(header, expanded)
	toggleStyle := t.theme.Muted
	if expanded && header.expandable {
		toggleStyle = t.theme.Accent
	}
	view.Text(toolContentInset, 0, toggle, toggleStyle)
	labelX := toolContentInset + text.Width(toggle) + 1
	limit := width
	if n := text.Width(header.status); n > 0 && n+labelX+1 < width {
		view.Text(width-n, 0, header.status, header.style)
		limit = width - n - 1
	}
	if limit > labelX {
		text.Of(header.label, t.theme.Text).Truncate(limit-labelX, t.glyphs.Ellipsis).Draw(view, labelX, 0)
	}
}

func (t *toolBlock) headerRow(header toolHeader, expanded bool) text.Row {
	value := strings.TrimSpace(t.toggle(header, expanded) + " " + header.label + " " + header.status)
	return text.Row{Content: text.Of(value, t.theme.Text)}
}

func (t *toolBlock) Rows(width int) []text.Row {
	if len(t.rows) == 1 {
		return t.rowText(&t.rows[0], width, t.expanded)
	}
	rows := []text.Row{t.headerRow(t.groupHeader(), t.expanded)}
	if t.showingDetails() {
		for i := range t.rows {
			copied := t.rowText(&t.rows[i], max(width-toolContentInset, 1), true)
			for index := range copied {
				copied[index].Offset += toolContentInset
			}
			rows = append(rows, copied...)
		}
	}
	return append(rows, text.Row{})
}

func (t *toolBlock) rowText(row *toolRow, width int, expanded bool) []text.Row {
	rows := []text.Row{t.headerRow(t.rowHeader(row), expanded)}
	if expanded {
		bodyWidth := max(width-toolContentInset, 1)
		for _, block := range t.detailBlocks(row) {
			height := block.HeightForWidth(bodyWidth)
			if copyable, ok := block.(text.Projector); ok {
				copied := copyable.Rows(bodyWidth)
				for i := range min(len(copied), height) {
					copied[i].Offset += toolContentInset
				}
				rows = append(rows, copied[:min(len(copied), height)]...)
				for range height - min(len(copied), height) {
					rows = append(rows, text.Row{})
				}
				continue
			}
			rows = append(rows, make([]text.Row, height)...)
		}
	}
	return append(rows, text.Row{})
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

func languageForPath(path string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	switch ext {
	case "yml":
		return "yaml"
	case "md":
		return "markdown"
	case "sh", "bash", "zsh":
		return "shell"
	case "js", "jsx":
		return "javascript"
	case "ts", "tsx":
		return "typescript"
	case "py":
		return "python"
	case "rs":
		return "rust"
	case "go", "json", "yaml", "toml", "xml", "html", "css", "sql":
		return ext
	default:
		return codeLanguagePlain
	}
}

package terminal

import (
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

type toolDisclosure interface {
	grid.Drawable
	SetExpanded(bool)
	Expandable() bool
	Expanded() bool
	ToggleExpanded() bool
}

type toolBlock struct {
	theme    kit.Theme
	glyphs   kit.Glyphs
	syntax   highlight.Renderer
	call     conversation.ToolCall
	label    string
	sections []toolSection
	expanded bool
	body     []grid.Drawable
	readerDocumentObservers
}

var (
	_ grid.Drawable  = (*toolBlock)(nil)
	_ text.Projector = (*toolBlock)(nil)
	_ toolDisclosure = (*toolBlock)(nil)
)

func newToolBlock(p blockPresentation, call conversation.ToolCall) *toolBlock {
	t := &toolBlock{theme: p.Theme, glyphs: p.Glyphs, syntax: p.Syntax}
	t.Update(call)
	return t
}

func (t *toolBlock) Update(call conversation.ToolCall) {
	t.call = call.Clone()
	t.rebuild()
}

func (t *toolBlock) AppendOutput(chunk string) {
	if chunk == "" {
		return
	}
	t.call.Output += chunk
	t.rebuild()
}

func (t *toolBlock) SetExpanded(expanded bool) { t.expanded = expanded && t.Expandable() }

func (t *toolBlock) Expandable() bool {
	return t.call.Status == conversation.ToolRunning || len(t.sections) > 0
}

func (t *toolBlock) Expanded() bool { return t.expanded && t.Expandable() }

func (t *toolBlock) ToggleExpanded() bool {
	if !t.Expandable() {
		t.expanded = false
		return false
	}
	t.expanded = !t.expanded
	return t.expanded
}

func (t *toolBlock) HeightForWidth(width int) int {
	rows := 1
	if t.Expanded() {
		for _, block := range t.detailBlocks() {
			rows = layout.Sum(rows, block.HeightForWidth(max(width-toolContentInset, 1)))
		}
	}
	return layout.Sum(rows, 1)
}

func (t *toolBlock) Draw(view grid.View) {
	width, height := view.Size()
	if width <= 0 || height <= 0 {
		return
	}
	toggle, label, right, statusStyle := t.header()
	contentRows := min(t.HeightForWidth(width)-1, height)
	for row := range contentRows {
		view.Text(0, row, t.glyphs.Vertical.String(), statusStyle)
	}

	contentWidth := max(width-toolContentInset, 0)
	if contentWidth <= 0 {
		return
	}
	toggleStyle := t.theme.Muted
	if t.Expanded() {
		toggleStyle = t.theme.Accent
	}
	view.Text(toolContentInset, 0, toggle, toggleStyle)
	labelX := toolContentInset + text.Width(toggle) + 1
	labelLimit := width
	if right != "" && text.Width(right)+text.Width(toggle)+2 < contentWidth {
		rightWidth := text.Width(right)
		view.Text(width-rightWidth, 0, right, statusStyle)
		labelLimit = width - rightWidth - 1
	}
	if labelWidth := labelLimit - labelX; labelWidth > 0 {
		text.Of(label, t.theme.Text).Truncate(labelWidth, t.glyphs.Ellipsis).Draw(view, labelX, 0)
	}
	if !t.Expanded() {
		return
	}
	y, bodyWidth := 1, max(width-toolContentInset, 0)
	for _, block := range t.detailBlocks() {
		rows := block.HeightForWidth(max(bodyWidth, 1))
		if y >= height {
			return
		}
		block.Draw(view.Sub(grid.Area(toolContentInset, y, bodyWidth, min(rows, height-y))))
		y += rows
	}
}

func (t *toolBlock) Rows(width int) []text.Row {
	toggle, label, right, _ := t.header()
	left := toggle + " " + label
	header := strings.TrimSpace(left + " " + right)
	rows := []text.Row{{Content: text.Of(header, t.theme.Text)}}
	if t.Expanded() {
		bodyWidth := max(width-toolContentInset, 1)
		for _, block := range t.detailBlocks() {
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

func (t *toolBlock) header() (toggle, label, status string, statusStyle grid.Style) {
	toggle = t.glyphs.Bullet
	if t.Expandable() {
		toggle = t.glyphs.Collapsed
	}
	if t.Expanded() {
		toggle = t.glyphs.Expanded
	}
	label = t.label
	statusStyle = t.theme.Muted
	switch t.call.Status {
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
		status = string(t.call.Status)
	}
	if t.call.ExitCode != nil && *t.call.ExitCode != 0 {
		status += " exit " + strconv.Itoa(*t.call.ExitCode)
	}
	if t.call.Duration > 0 {
		status += " " + format.Duration(t.call.Duration)
	}
	return toggle, label, strings.TrimSpace(status), statusStyle
}

func (t *toolBlock) rebuild() {
	t.label = toolLabel(t.call)
	t.sections = toolSections(t.call, inlineToolDetail)
	t.body = nil
	t.notify()
}

func (t *toolBlock) detailBlocks() []grid.Drawable {
	if t.body == nil {
		t.body = renderToolSections(blockPresentation{Theme: t.theme, Glyphs: t.glyphs, Syntax: t.syntax}, t.sections, inlineToolDetail)
	}
	return t.body
}

func (t *toolBlock) readerDocument() readerDocument {
	_, _, status, _ := t.header()
	return readerDocument{Title: t.label, Detail: status, Sections: toolSections(t.call, fullToolDetail)}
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

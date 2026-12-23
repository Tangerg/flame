package terminal

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// columnRows starts every detail at one column and keeps a key at the right
// edge, so a list scans in columns.
type columnRows struct {
	base.DefaultCompletionRenderer
	column int
	key    func(base.Candidate) string
}

const (
	columnGap        = 2
	keyColumnMinimum = 72
)

func (r columnRows) DrawRow(view grid.View, item base.Candidate, selected bool, look base.Look) {
	width, _ := view.Size()
	style := look.Subtle
	if selected {
		view.Fill(view.Bounds(), look.Text.Merge(look.Selection))
		style = look.Selection.Merge(style)
	}
	if r.key != nil && width >= keyColumnMinimum {
		if key := text.Of(r.key(item), style); len(key) > 0 {
			key.Draw(view, width-key.Width(), 0)
			width -= key.Width() + columnGap
		}
	}
	column := min(r.column, max(16, width/3))
	if room := width - column; room > 0 {
		item.Detail = text.Of(item.Detail, look.Subtle).Truncate(room, look.Ellipsis).String()
	}
	used := min(width, max(r.Width(item), column+text.Width(item.Detail)))
	r.DefaultCompletionRenderer.DrawRow(view.Sub(grid.Area(0, 0, used, 1)), item, selected, look)
}

type picker[T any] struct {
	theme  kit.Theme
	glyphs kit.Glyphs
	*kit.Picker[T]
	group     *scene.Group
	total     func() int
	indicator func(T) text.Line
	matched   func(T) (label, detail []int)
	label     func(T) string
	detail    func(T) string
	hint      string
	align     layout.Align
	empty     func() string
	renderer  base.CompletionRenderer

	preview     func(T, int) kit.Stack
	previewRows int
}

type pickerConfig[T any] struct {
	placeholder string
	footer      scene.Element
	source      func(string, func(string, []T, error)) func()
	status      func(bool, error)
	label       func(T) string
	detail      func(T) string
	same        func(T, T) bool
	choose      func(T)
	// preview shows what the highlighted row leaves out. It is empty when the
	// row already says everything.
	preview     func(item T, width int) kit.Stack
	previewRows int
}

func newPicker[T any](theme kit.Theme, glyphs kit.Glyphs, config pickerConfig[T]) *picker[T] {
	p := &picker[T]{theme: theme, glyphs: glyphs, label: config.label, detail: config.detail, align: layout.End,
		preview: config.preview, previewRows: cmp.Or(config.previewRows, defaultPreviewRows)}
	if config.footer.IsZero() {
		config.footer = scene.NewElement(scene.ElementConfig{Paint: p.footer})
	}
	p.Picker = kit.NewPicker(kit.PickerConfig[T]{
		Scope: theme.Scope(), Glyphs: glyphs, Placeholder: config.placeholder, Text: p.itemText,
		Filter: base.FilterConfig[T]{Row: p.row, Same: config.same, Activate: func(_ int, item T) { config.choose(item) }},
		Source: config.source, Status: config.status,
	})
	p.group = scene.NewGroup(scene.GroupConfig{
		Items:   []scene.Item{{Element: p.Picker.Element()}, {Element: scene.NewElement(scene.ElementConfig{Paint: p.drawPreview})}, {Element: config.footer}},
		Layout:  p.layout,
		Element: scene.ElementConfig{Measure: layout.MeasureRows(p.rows)},
	})
	return p
}

const (
	spacedPickerRows   = 10
	previewPickerRows  = 7
	defaultPreviewRows = 4
)

// rows sizes for the unfiltered list so typing never moves the search field.
func (p *picker[T]) rows(width int) int {
	rows := 3 + max(p.Filter().Len(), 1)
	if p.previews(width) {
		rows += 1 + p.previewRows
	}
	return rows
}

func (p *picker[T]) previews(width int) bool {
	return p.preview != nil && slices.ContainsFunc(p.Filter().Items(), func(item T) bool { return len(p.preview(item, width)) > 0 })
}

func (p *picker[T]) layout(space image.Point, _ []scene.Item) []image.Rectangle {
	footer, gap, preview := min(1, max(0, space.Y-2)), 0, 0
	if space.Y >= min(spacedPickerRows, p.rows(space.X)) {
		gap = 1
	}
	body := space.Y - footer - gap
	if space.Y >= previewPickerRows && p.previews(space.X) {
		preview = min(p.previewRows, max(space.Y/3, body-1-p.Filter().Len())-gap)
		body -= preview + gap
	}
	return []image.Rectangle{
		grid.Area(0, 0, space.X, body), grid.Area(0, body+gap, space.X, preview), grid.Area(0, space.Y-footer, space.X, footer),
	}
}

func (p *picker[T]) drawPreview(frame scene.Frame) {
	if item, ok := p.Current(); ok && p.preview != nil {
		width, _ := frame.Size()
		p.preview(item, width).Draw(frame.View)
	}
}

// previewInset aligns a preview with the labels above it.
func previewInset(glyphs kit.Glyphs) int { return text.Width(glyphs.Marker) + 1 }

func previewLines(lines []text.Line, glyphs kit.Glyphs) kit.Stack {
	stack := make(kit.Stack, 0, len(lines))
	for _, line := range lines {
		stack = append(stack, kit.Indent{Body: kit.Split{Start: line, Ellipsis: glyphs.Ellipsis}, Left: previewInset(glyphs)})
	}
	return stack
}

func (p *picker[T]) Element() scene.Element { return p.group.Element() }

func (p *picker[T]) itemText(item T) string {
	return p.label(item) + " " + p.detail(item)
}

func (p *picker[T]) footer(frame scene.Frame) {
	hint := p.hint
	if hint == "" {
		hint = "· enter select · esc close"
	}
	total := p.Filter().Len()
	if p.total != nil {
		total = p.total()
	}
	matched := p.Filter().Matched()
	label := fmt.Sprintf("%d/%d %s", matched, total, hint)
	if total == 0 && p.empty != nil {
		label = p.empty()
	} else if matched == 0 {
		label = "No matches · edit the search or press esc"
	}
	for text.Width(label) > frame.Bounds().Dx() {
		end := strings.LastIndex(label, format.Separator)
		if end < 0 {
			break
		}
		label = label[:end]
	}
	kit.Label{Text: label, Style: p.theme.Subtle, Align: p.align, Ellipsis: p.glyphs.Ellipsis}.Draw(frame.View)
}

func (p *picker[T]) row(view grid.View, _ int, item T, match fuzzy.Match, selected bool) {
	row := p.renderer
	if row == nil {
		plain := base.DefaultCompletionRenderer{Marker: p.glyphs.Marker}
		if p.indicator != nil {
			plain.Indicator = p.indicator(item)
			if selected {
				for i := range plain.Indicator {
					plain.Indicator[i].Style = p.theme.Selection.Merge(plain.Indicator[i].Style)
				}
			}
		}
		row = plain
	}
	candidate := base.Candidate{Label: p.label(item), Detail: p.detail(item)}
	if p.matched != nil {
		candidate.LabelMatches, candidate.DetailMatches = p.matched(item)
	} else {
		// Local filters match the two fields joined by one space in itemText.
		for _, at := range match.At {
			switch {
			case at < len(candidate.Label):
				candidate.LabelMatches = append(candidate.LabelMatches, at)
			case at > len(candidate.Label):
				candidate.DetailMatches = append(candidate.DetailMatches, at-len(candidate.Label)-1)
			}
		}
	}
	// A short detail such as an age stays in view beside a long label.
	if width, _ := view.Size(); p.renderer == nil && candidate.Detail != "" && text.Width(candidate.Detail) <= max(shortPickerDetail, width/3) {
		style := p.theme.Subtle
		if selected {
			view.Fill(view.Bounds(), p.theme.Text.Merge(p.theme.Selection))
			style = p.theme.Selection.Merge(style)
		}
		detail := text.Highlight(candidate.Detail, candidate.DetailMatches, style, style.Merge(p.theme.Accent))
		if used := width - detail.Width() - columnGap; used > 0 {
			detail.Draw(view, width-detail.Width(), 0)
			candidate.Detail = ""
			view = view.Sub(grid.Area(0, 0, used, 1))
		}
	}
	row.DrawRow(view, candidate, selected, p.theme.Look(p.glyphs))
}

const shortPickerDetail = 12

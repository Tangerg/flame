package terminal

import (
	"fmt"
	"image"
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
	empty     func() string
	renderer  base.CompletionRenderer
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
}

func newPicker[T any](theme kit.Theme, glyphs kit.Glyphs, config pickerConfig[T]) *picker[T] {
	p := &picker[T]{theme: theme, glyphs: glyphs, label: config.label, detail: config.detail}
	if config.footer.IsZero() {
		config.footer = scene.NewElement(scene.ElementConfig{Paint: p.footer})
	}
	p.Picker = kit.NewPicker(kit.PickerConfig[T]{
		Scope: theme.Scope(), Glyphs: glyphs, Placeholder: config.placeholder, Text: p.itemText,
		Filter: base.FilterConfig[T]{Row: p.row, Same: config.same, Activate: func(_ int, item T) { config.choose(item) }},
		Source: config.source, Status: config.status,
	})
	p.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: p.Picker.Element()}, {Element: config.footer}},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			footer := min(1, max(0, space.Y-2))
			gap := 0
			if space.Y >= spacedPickerRows {
				gap = 1
			}
			return []image.Rectangle{grid.Area(0, 0, space.X, space.Y-footer-gap), grid.Area(0, space.Y-footer, space.X, footer)}
		},
	})
	return p
}

const spacedPickerRows = 10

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
	kit.Label{Text: label, Style: p.theme.Subtle, Align: layout.End, Ellipsis: p.glyphs.Ellipsis}.Draw(frame.View)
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

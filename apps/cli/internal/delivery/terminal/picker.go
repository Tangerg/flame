package terminal

import (
	"fmt"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const pickerDetailGap = 3

type picker[T any] struct {
	theme  kit.Theme
	glyphs kit.Glyphs
	*kit.Picker[T]
	total     func() int
	indicator func(T) text.Line
	label     func(T) string
	detail    func(T) string
	hint      string
}

type pickerConfig[T any] struct {
	placeholder  string
	queryChanged func(string)
	label        func(T) string
	detail       func(T) string
	same         func(T, T) bool
	choose       func(T)
}

func newPicker[T any](theme kit.Theme, glyphs kit.Glyphs, config pickerConfig[T]) *picker[T] {
	p := &picker[T]{theme: theme, glyphs: glyphs, label: config.label, detail: config.detail}
	p.Picker = kit.NewPicker(kit.PickerConfig[T]{
		Scope: theme.Scope(), Glyphs: glyphs, Placeholder: config.placeholder, Text: p.itemText,
		Filter:       base.FilterConfig[T]{Row: p.row, Same: config.same, Activate: func(_ int, item T) { config.choose(item) }},
		QueryChanged: config.queryChanged,
		Footer:       scene.NewElement(scene.ElementConfig{Paint: p.footer}),
	})
	return p
}

func (p *picker[T]) itemText(item T) string {
	return p.label(item) + " " + p.detail(item)
}

func (p *picker[T]) footer(frame scene.Frame) {
	hint := p.hint
	if hint == "" {
		hint = "· up/down move · enter select · esc close"
	}
	total := p.Filter().Len()
	if p.total != nil {
		total = p.total()
	}
	matched := p.Filter().Matched()
	label := fmt.Sprintf("%d/%d %s", matched, total, hint)
	if matched == 0 {
		label = "No matches · edit the search or press esc"
	}
	kit.Label{Text: label, Style: p.theme.Subtle, Align: layout.End, Ellipsis: p.glyphs.Ellipsis}.Draw(frame.View)
}

func (p *picker[T]) row(view grid.View, _ int, item T, match fuzzy.Match, selected bool) {
	width, _ := view.Size()
	if width <= 0 {
		return
	}
	base := p.theme.Text
	prefixWidth := text.Width(p.glyphs.Marker) + 1
	if selected {
		base = base.Merge(p.theme.Selection)
		view.Fill(view.Bounds(), p.theme.Selection)
		view.Text(0, 0, p.glyphs.Marker, base.Merge(p.theme.Accent))
	}
	accent := base.Merge(p.theme.Accent)
	if p.indicator != nil {
		prefixWidth += p.indicator(item).Draw(view, prefixWidth, 0)
	}
	if width <= prefixWidth {
		return
	}
	label := p.label(item)
	shown := text.Highlight(label, match.At, base, accent).Truncate(width-prefixWidth, p.glyphs.Ellipsis)
	used := shown.Draw(view, prefixWidth, 0)
	room := width - prefixWidth - used - pickerDetailGap
	if room <= text.Width(p.glyphs.Ellipsis) {
		return
	}
	var offsets []int
	for _, at := range match.At {
		if at > len(label) {
			offsets = append(offsets, at-len(label)-1)
		}
	}
	detail := text.Highlight(p.detail(item), offsets, base.Merge(p.theme.Subtle), accent).Truncate(room, p.glyphs.Ellipsis)
	detail.Draw(view, width-detail.Width(), 0)
}

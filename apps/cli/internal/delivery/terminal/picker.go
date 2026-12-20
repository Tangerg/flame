package terminal

import (
	"fmt"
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

type picker[T any] struct {
	theme  kit.Theme
	glyphs kit.Glyphs
	*kit.Picker[T]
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
		Footer: config.footer,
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
	row.DrawRow(view, candidate, selected, p.theme.Look(p.glyphs))
}

package terminal

import (
	"fmt"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const pickerDetailGap = 3

type picker[T any] struct {
	theme     kit.Theme
	glyphs    kit.Glyphs
	query     *kit.Editor
	items     *base.Filter[T]
	total     int
	search    func(string)
	indicator func(T) text.Line
	label     func(T) string
	detail    func(T) string
	cancel    func()
	hint      string
	group     *scene.Group
}

type pickerConfig[T any] struct {
	placeholder string
	label       func(T) string
	detail      func(T) string
	same        func(T, T) bool
	choose      func(T)
}

func newPicker[T any](theme kit.Theme, glyphs kit.Glyphs, config pickerConfig[T]) *picker[T] {
	p := &picker[T]{theme: theme, glyphs: glyphs, label: config.label, detail: config.detail}
	p.query = kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{
			MaxRows: 1,
		},
		Scope:  theme.Scope(),
		Glyphs: glyphs,
		Prompt: glyphs.Marker + " ",
	})
	p.query.Controller().SetPlaceholder(config.placeholder)
	p.items = base.NewFilter(base.FilterConfig[T]{
		Row:      p.row,
		Same:     config.same,
		Activate: func(_ int, item T) { config.choose(item) },
	})
	p.search = p.items.SetPattern
	p.query.Controller().Session().Subscribe(func(base.ChangeMap) {
		p.search(p.query.Controller().Text())
	})
	return p
}

func (p *picker[T]) itemText(item T) string {
	return p.label(item) + " " + p.detail(item)
}

func (p *picker[T]) SetItems(items []T) {
	p.total = len(items)
	p.items.SetItems(items, p.itemText)
}

func (p *picker[T]) Current() (T, bool) { return p.items.Current() }

func (p *picker[T]) Reset() {
	p.query.Controller().Clear()
	p.items.Select(0)
}

func (p *picker[T]) Element() scene.Element {
	if p.group == nil {
		footer := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
			hint := p.hint
			if hint == "" {
				hint = "· up/down move · enter select · esc close"
			}
			label := fmt.Sprintf("%d/%d %s", p.items.Matched(), p.total, hint)
			if p.items.Matched() == 0 {
				label = "No matches · edit the search or press esc"
			}
			kit.Label{Text: label, Style: p.theme.Subtle, Align: layout.End, Ellipsis: p.glyphs.Ellipsis}.Draw(frame.View)
		}})
		p.group = scene.NewGroup(scene.GroupConfig{
			Axis:  layout.Down,
			Items: []scene.Item{{Element: p.query.Element(), Size: layout.Fixed(1)}, {Element: p.items.Element(), Size: layout.Flex(1)}, {Element: footer, Size: layout.Fixed(1)}},
			Element: scene.ElementConfig{Preview: func(event scene.Event) scene.EventResult {
				key, ok := event.Input().(input.Key)
				if !ok || !key.Down() {
					return scene.EventResult{}
				}
				return scene.EventResult{Consumed: p.handleKey(key)}
			}},
		})
	}
	return p.group.Element()
}

func (p *picker[T]) handleKey(key input.Key) bool {
	if key.Code == input.Enter {
		p.items.Do(base.Activate)
		return true
	}
	if key.Code == input.Esc {
		if p.cancel != nil {
			p.cancel()
		}
		return true
	}
	for _, code := range [...]input.Code{input.Up, input.Down, input.PageUp, input.PageDown, input.Home, input.End} {
		if key.Code == code {
			return p.items.Handle(key)
		}
	}
	return false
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

package terminal

import (
	"fmt"
	"image"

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
	theme            kit.Theme
	glyphs           kit.Glyphs
	query            *kit.Editor
	items            *base.Filter[T]
	total            int
	search           func(string)
	indicator        func(T) text.Line
	label            func(T) string
	detail           func(T) string
	pick             func(T)
	cancel           func()
	selectionChanged func()
	hint             string
	group            *scene.Group

	press pointerPress[int]
}

type pickerConfig[T any] struct {
	placeholder string
	label       func(T) string
	detail      func(T) string
	same        func(T, T) bool
	choose      func(T)
}

func newPicker[T any](theme kit.Theme, glyphs kit.Glyphs, config pickerConfig[T]) *picker[T] {
	p := &picker[T]{theme: theme, glyphs: glyphs, label: config.label, detail: config.detail, pick: config.choose}
	p.query = kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{
			MaxRows: 1,
		},
		Scope:  theme.Scope(),
		Glyphs: glyphs,
		Prompt: glyphs.Marker + " ",
	})
	p.query.Controller().SetPlaceholder(config.placeholder)
	p.items = base.NewFilter(base.FilterConfig[T]{Row: p.row, Same: config.same})
	p.search = p.items.SetPattern
	p.query.Controller().Session().Subscribe(func(base.ChangeMap) {
		p.press.cancel()
		p.search(p.query.Controller().Text())
		p.notifySelection()
	})
	return p
}

func (p *picker[T]) SetItems(items []T) {
	p.setMatches(items, len(items))
}

func (p *picker[T]) setMatches(items []T, total int) {
	p.press.cancel()
	p.total = total
	p.items.SetItems(items, func(item T) string { return p.label(item) + " " + p.detail(item) })
}

func (p *picker[T]) Current() (T, bool) { return p.items.Current() }

func (p *picker[T]) notifySelection() {
	if p.selectionChanged != nil {
		p.selectionChanged()
	}
}

func (p *picker[T]) cancelPress() { p.press.cancel() }

func (p *picker[T]) Reset() {
	p.query.Controller().Clear()
	p.items.Select(0)
	p.press.cancel()
}

func (p *picker[T]) Element() scene.Element {
	if p.group == nil {
		list := scene.NewGroup(scene.GroupConfig{
			Items: []scene.Item{{Element: p.items.Element(), Size: layout.Flex(1)}},
			Element: scene.ElementConfig{Focusable: func() bool { return true },
				FocusChanged: func(has bool) {
					if !has {
						p.press.cancel()
					}
				},
				Preview: func(event scene.Event) scene.EventResult {
					mouse, ok := event.Input().(input.Mouse)
					if !ok {
						return scene.EventResult{}
					}
					if !event.CurrentLayout() {
						p.press.cancel()
						return scene.EventResult{Consumed: true}
					}
					consumed := p.handleListMouse(mouse)
					if consumed {
						p.notifySelection()
					}
					return scene.EventResult{Consumed: consumed, Capture: consumed && mouse.Action == input.MouseDown, Focus: consumed && mouse.Action == input.MouseDown}
				}, Detached: func() { p.press.cancel() }},
		})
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
			Items: []scene.Item{{Element: p.query.Element(), Size: layout.Fixed(1)}, {Element: list.Element(), Size: layout.Flex(1)}, {Element: footer, Size: layout.Fixed(1)}},
			Element: scene.ElementConfig{Preview: func(event scene.Event) scene.EventResult {
				key, ok := event.Input().(input.Key)
				if !ok || !key.Down() {
					return scene.EventResult{}
				}
				p.press.cancel()
				return scene.EventResult{Consumed: p.handleKey(key, key)}
			}},
		})
	}
	return p.group.Element()
}

func (p *picker[T]) handleKey(key input.Key, event input.Event) bool {
	if key.Code == input.Enter {
		if item, ok := p.items.Current(); ok && p.pick != nil {
			p.pick(item)
		}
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
			handled := p.items.Handle(event)
			p.notifySelection()
			return handled
		}
	}
	return false
}

func (p *picker[T]) handleListMouse(mouse input.Mouse) bool {
	switch mouse.Action {
	case input.MouseCancel:
		p.press.cancel()
		return true
	case input.WheelUp, input.WheelDown:
		p.press.cancel()
		return p.items.Handle(mouse)
	case input.MouseDown:
		if mouse.Button != input.ButtonLeft || !p.items.Handle(mouse) {
			p.press.cancel()
			return false
		}
		p.press.begin(p.items.Selected())
		return true
	case input.MouseDrag:
		if mouse.Button != input.ButtonLeft || !p.press.drag() {
			p.press.cancel()
			return false
		}
		p.items.Handle(mouse)
		return true
	case input.MouseUp:
		return p.releaseListPress(mouse)
	default:
		return p.items.Handle(mouse)
	}
}

func (p *picker[T]) releaseListPress(mouse input.Mouse) bool {
	if _, held := p.press.pressed(); mouse.Button != input.ButtonLeft || !held {
		p.press.cancel()
		return false
	}
	pressed, click := p.press.release()
	if !click || p.listIndexAt(mouse.Pos) != pressed || p.items.Selected() != pressed {
		return true
	}
	if item, ok := p.items.Current(); ok && p.pick != nil {
		p.pick(item)
	}
	return true
}

func (p *picker[T]) listIndexAt(point image.Point) int {
	index, ok := p.items.Hit(point)
	if !ok {
		return -1
	}
	return index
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

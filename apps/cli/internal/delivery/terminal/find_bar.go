package terminal

import (
	"fmt"
	"image"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type findConfig struct {
	title     string
	clipboard base.Clipboard
	target    func() (*readingSearch, *base.Transcript)
	accept    func()
	notify    func(string)
	reader    *base.Layers
	bounds    func(image.Point) image.Rectangle
}

type findBar struct {
	layers  *base.Layers
	bar     scene.Element
	opener  scene.FocusBookmark
	field   *base.Editor
	config  findConfig
	prompts *interruptPrompts
	footer  scene.Snapshot[findFooter]
}

type findFooter struct {
	revision uint64
	review   reviewShortcut
	controls []footerControl
}

func newFindBar(stack *workspaceScene, theme kit.Theme, glyphs kit.Glyphs, config findConfig) *findBar {
	editor := kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{SingleLine: true, Placeholder: "Search text", Clipboard: config.clipboard},
		Scope:    theme.Scope(), Glyphs: glyphs, Prompt: glyphs.Marker + " ",
	})
	p := &findBar{field: editor.Controller(), config: config}
	footer := scene.NewElement(scene.ElementConfig{
		Paint:  func(frame scene.Frame) { p.drawFooter(frame, theme, glyphs) },
		Handle: p.click,
	})
	body := scene.NewGroup(scene.GroupConfig{
		Axis:    layout.Down,
		Element: scene.ElementConfig{Preview: p.preview},
		Items: []scene.Item{
			{Element: editor.Element(), Size: layout.Fixed(1)},
			{Element: footer, Size: layout.Fixed(1)},
		},
	})
	where := layout.Placement{Anchor: layout.Bottom, Height: findBarHeight}
	var panel scene.Element
	var overlay scene.ElementConfig
	if config.reader != nil {
		// The reader already supplies the outer border and global shortcuts.
		p.layers = config.reader
		where.Height = readerFindHeight
		heading := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
			width, _ := frame.Size()
			text.Of(glyphs.Rule, theme.Divider).Tile(frame.View, 0)
			text.Of(" "+config.title+" ", theme.Strong).Truncate(max(0, width-1), glyphs.Ellipsis).Draw(frame.View, 1, 0)
		}})
		panel = scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{
			{Element: heading, Size: layout.Fixed(1)},
			{Element: body.Element(), Size: layout.Flex(1)},
		}}).Element()
	} else {
		p.layers = &stack.Layers
		overlay.Preview = stack.preview
		panel = kit.NewPanel(kit.PanelConfig{
			Scope: theme.Scope(), Content: body.Element(),
			Box: kit.Box{Title: config.title, Glyphs: glyphs, Padding: layout.Symmetric(0, 1)},
		}).Element()
	}
	// A local query can start in the same input batch as its shortcut. Keep
	// it in the current layer so keys and bracketed pastes reach one editor.
	p.bar = scene.NewGroup(scene.GroupConfig{
		Overlay: true, Element: overlay,
		Items: []scene.Item{{Element: panel}},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			if config.bounds != nil {
				bounds := config.bounds(space)
				return []image.Rectangle{where.In(bounds.Size()).Add(bounds.Min)}
			}
			return []image.Rectangle{where.In(space)}
		},
	}).Element()
	p.field.Session().Subscribe(func(base.ChangeMap) {
		if !p.bar.Alive() {
			return
		}
		search, content := config.target()
		query := strings.TrimSpace(p.field.Text())
		if query != search.Query() {
			search.bookmark(content)
			search.begin(content, query)
		}
	})
	return p
}

func (p *findBar) show() {
	search, _ := p.config.target()
	p.field.Session().Reset(search.Query())
	p.field.SelectAll()
	p.opener = p.layers.Content().RememberFocus()
	p.layers.Show(p.bar)
	if err := p.field.Element().RequestFocus(); err != nil {
		p.dismiss()
		p.config.notify("could not focus search: " + err.Error())
	}
}

func (p *findBar) dismiss() {
	if p.layers.Dismiss(p.bar) {
		p.opener.Restore()
		p.opener = scene.FocusBookmark{}
		search, content := p.config.target()
		search.cancelPreview(content)
	}
}

func (p *findBar) preview(event scene.Event) scene.EventResult {
	key, ok := event.Input().(input.Key)
	if !ok || !key.Down() {
		return event.Result(false)
	}
	switch {
	case key.Is(input.Esc, 0):
		if key.Transition == input.Press {
			p.do(base.Cancel)
		}
	case key.Is(input.Tab, 0):
		if shown, ok := p.footer.Presented(p.bar); ok && key.Transition == input.Press {
			p.prompts.resumeReview(shown.review)
		}
	case key.Is(input.Enter, 0):
		if key.Transition == input.Press {
			p.do(base.Submit)
		}
	case key.Is(input.F3, 0), key.Is(input.Down, 0), key.Chord() == input.Ctrl.Rune('n'):
		p.do(nextMatch)
	case key.Is(input.F3, input.Shift), key.Is(input.Up, 0), key.Chord() == input.Ctrl.Rune('p'):
		p.do(previousMatch)
	default:
		return event.Result(false)
	}
	return event.Result(true)
}

func (p *findBar) do(action keymap.Action) {
	search, content := p.config.target()
	switch action {
	case base.Submit:
		search.preview = nil
		if search.Query() != "" {
			search.Step(content, 0)
		}
		p.dismiss()
		p.config.accept()
	case base.Cancel:
		p.dismiss()
	case previousMatch, nextMatch:
		if search.Query() == "" {
			return
		}
		search.bookmark(content)
		delta := 1
		if action == previousMatch {
			delta = -1
		}
		search.Step(content, delta)
	}
}

func (p *findBar) drawFooter(frame scene.Frame, theme kit.Theme, glyphs kit.Glyphs) {
	search, content := p.config.target()
	shown := findFooter{revision: p.field.Revision(), review: p.prompts.shortcut()}
	width := shown.review.draw(frame.View, 0, theme, &shown.controls)
	status, style := "", theme.Accent
	view := content.Layout()
	matches := 0
	switch {
	case search.Pending(view):
		status = "Searching" + glyphs.Ellipsis
	case search.problem != nil:
		status, style = "Search failed · "+statusLineText(search.problem.Error()), theme.Danger
	case search.Query() != "":
		matches = content.MatchCount(view)
		if matches > 0 {
			status = fmt.Sprintf("%d/%d", content.CurrentMatch(view)+1, matches)
		} else {
			status, style = "No matches", theme.Warning
		}
	}
	const keep = "enter keep"
	cancel := "esc cancel"
	if search.problem == nil && text.Width(status+"  "+cancel) > width {
		cancel = "esc"
	}
	room := max(0, width-text.Width(cancel)-2)
	x := text.Of(status, style).Truncate(room, glyphs.Ellipsis).Draw(frame.View, 0, 0)
	if x > 0 {
		x += 2
	}
	add := func(action keymap.Action, label string) {
		line := text.Of(label, theme.Subtle)
		if x+line.Width() > width {
			return
		}
		area := grid.Area(x, 0, line.Width(), 1)
		shown.controls = append(shown.controls, footerControl{action: action, area: area})
		x += line.Draw(frame.View, x, 0) + 2
	}
	if x+text.Width(keep) <= room {
		add(base.Submit, keep)
	}
	add(base.Cancel, cancel)
	if matches > 1 {
		add(previousMatch, glyphs.Ascending+" prev")
		add(nextMatch, glyphs.Descending+" next")
	}
	p.footer.Stage(frame, shown)
}

func (p *findBar) click(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok || !mouse.Presses(input.ButtonLeft) {
		return event.Result(false)
	}
	if shown, ok := event.Read(&p.footer); ok && p.bar.FocusedWithin() && shown.revision == p.field.Revision() {
		for _, control := range shown.controls {
			if mouse.Pos.In(control.area) {
				if control.action == openReview {
					p.prompts.resumeReview(shown.review)
				} else {
					p.do(control.action)
				}
				break
			}
		}
	}
	return event.Result(true)
}

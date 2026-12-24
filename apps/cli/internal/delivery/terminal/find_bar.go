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

const findBarHeight = 4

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
	footer  scene.Snapshot[footerControls]
}

func newFindBar(stack *workspaceScene, theme kit.Theme, config findConfig) *findBar {
	editor := kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{SingleLine: true, Placeholder: "Search text", Clipboard: config.clipboard},
		Scope:    theme.Scope(), Prompt: kit.Glyphs.Prompt,
	})
	p := &findBar{field: editor.Controller(), config: config}
	footer := scene.NewElement(scene.ElementConfig{
		Paint:  func(frame scene.Frame) { p.drawFooter(frame, theme) },
		Handle: p.click,
	})
	body := scene.NewGroup(scene.GroupConfig{
		Axis:    layout.Down,
		Element: scene.ElementConfig{Shortcut: onKey(p.handleKey)},
		Items: []scene.Item{
			{Element: editor.Element(), Size: layout.Fixed(1)},
			{Element: footer, Size: layout.Fixed(1)},
		},
	})
	panel := kit.NewPanel(kit.PanelConfig{
		Scope: quietFrame(theme).Scope(), Content: body.Element(),
		Frame: kit.Frame{Title: " " + config.title + " ", Padding: layout.Symmetric(0, 1)},
	}).Element()
	p.layers = config.reader
	if p.layers == nil {
		// The reader already supplies the global shortcuts.
		p.layers, panel = stack.Layers, stack.layer(panel)
	}
	// A local query can start in the same input batch as its shortcut. Keep
	// it in the current layer so keys and bracketed pastes reach one editor.
	p.bar = scene.NewGroup(scene.GroupConfig{
		Overlay: true,
		Items:   []scene.Item{{Element: panel}},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			bounds := image.Rectangle{Max: space.Point}
			if config.bounds != nil {
				bounds = config.bounds(space.Point)
			}
			bounds.Max.Y -= pageMargin(space.Y)
			bounds.Min.Y = max(0, bounds.Max.Y-findBarHeight)
			return []image.Rectangle{bounds}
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

func (p *findBar) handleKey(key input.Key) bool {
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
		return false
	}
	return true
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

func (p *findBar) drawFooter(frame scene.Frame, theme kit.Theme) {
	search, content := p.config.target()
	shown := footerControls{query: search.Query(), review: p.prompts.shortcut()}
	width := shown.review.draw(frame.View, theme, &shown.controls)
	status, style := "", theme.Text
	view := content.Layout()
	matches := 0
	switch {
	case search.Pending(view):
		status = "Searching" + theme.Glyphs.Ellipsis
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
	keep := keyHint{key: "enter", label: "keep", action: base.Submit}
	cancel := keyHint{key: "esc", label: "cancel", action: base.Cancel}
	hints := []keyHint{keep, cancel}
	if matches > 1 {
		hints = append(hints,
			keyHint{key: theme.Glyphs.Ascending, label: "prev", action: previousMatch},
			keyHint{key: theme.Glyphs.Descending, label: "next", action: nextMatch})
	}
	// The way out stays visible when a problem needs the room.
	x := text.Of(status, style).Truncate(max(0, width-controlGap-cancel.line(theme).Width()), theme.Glyphs.Ellipsis).Draw(frame.View, 0, 0)
	if x > 0 {
		x += controlGap
	}
	if x+keep.line(theme).Width()+controlGap+cancel.line(theme).Width() > width {
		hints = hints[1:]
	}
	for _, control := range drawKeyHints(frame.View.Sub(grid.Area(x, 0, width-x, 1)), theme, hints, keyHint{}) {
		control.area = control.area.Add(image.Pt(x, 0))
		shown.controls = append(shown.controls, control)
	}
	p.footer.Stage(frame, shown)
}

func (p *findBar) click(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok || !mouse.Presses(input.ButtonLeft) {
		return event.Result(false)
	}
	target, _ := event.Read(&p.footer, func(footer footerControls) footerTarget { return footer.at(mouse.Pos) })
	search, _ := p.config.target()
	if !p.bar.FocusedWithin() || !target.current(search.Query()) {
		return event.Result(true)
	}
	if target.action == openReview {
		p.prompts.resumeReview(target.review)
	} else {
		p.do(target.action)
	}
	return event.Result(true)
}

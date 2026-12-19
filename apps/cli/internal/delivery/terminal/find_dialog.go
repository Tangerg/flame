package terminal

import (
	"fmt"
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
}

type findDialog struct {
	dialog  *base.Dialog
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

func newFindDialog(stack *workspaceScene, theme kit.Theme, glyphs kit.Glyphs, config findConfig) *findDialog {
	editor := kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{SingleLine: true, Placeholder: "Search text", Clipboard: config.clipboard},
		Scope:    theme.Scope(), Glyphs: glyphs, Prompt: glyphs.Marker + " ",
	})
	p := &findDialog{field: editor.Controller(), config: config}
	footer := scene.NewElement(scene.ElementConfig{
		Paint:  func(frame scene.Frame) { p.drawFooter(frame, theme, glyphs) },
		Handle: p.click,
	})
	body := scene.NewGroup(scene.GroupConfig{
		Axis: layout.Down,
		Element: scene.ElementConfig{Shortcut: func(event scene.Event) scene.EventResult {
			return p.typeAhead(stack, event)
		}},
		Items: []scene.Item{
			{Element: editor.Element(), Size: layout.Fixed(1)},
			{Element: footer, Size: layout.Fixed(1)},
		},
	})
	p.dialog = stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title: config.title, Content: body.Element(), Preview: p.preview,
			Dismissed: func() {
				search, content := config.target()
				search.cancelPreview(content)
			},
		},
		Scope: theme.Scope(), Glyphs: glyphs,
		Where: layout.Placement{Anchor: layout.Bottom, Height: findDialogHeight},
	})
	p.field.Session().Subscribe(func(base.ChangeMap) {
		if !p.dialog.Open() {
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

func (p *findDialog) show() {
	search, _ := p.config.target()
	p.field.Session().Reset(search.Query())
	p.field.SelectAll()
	p.dialog.Show()
}

// A user can type /query and keep or cancel it before the bar's first frame.
// This shortcut belongs only to the local search. Tab must still address a
// review the user has seen, and decision forms keep their presentation guard.
func (p *findDialog) typeAhead(stack *workspaceScene, event scene.Event) scene.EventResult {
	key, ok := event.Input().(input.Key)
	if !ok || !key.Down() || key.Code == input.Tab || !p.dialog.Foreground() {
		return event.Result(false)
	}
	if _, shown := p.footer.Presented(p.dialog.Element()); shown {
		return event.Result(false)
	}
	if result := stack.preview(event); result.Consumed {
		return result
	}
	if key.Is(input.Esc, 0) && key.Transition == input.Press {
		p.do(base.Cancel)
		return event.Result(true)
	}
	if key.Typed() != "" || key.Is(input.Backspace, 0) {
		return event.Result(p.field.Handle(key))
	}
	return p.preview(event)
}

func (p *findDialog) preview(event scene.Event) scene.EventResult {
	key, ok := event.Input().(input.Key)
	if !ok || !key.Down() {
		return event.Result(false)
	}
	switch {
	case key.Is(input.Tab, 0):
		shown, ok := p.footer.Presented(p.dialog.Element())
		if !ok || shown.review.dialog == nil {
			return event.Result(false)
		}
		if key.Transition == input.Press {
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

func (p *findDialog) do(action keymap.Action) {
	search, content := p.config.target()
	switch action {
	case base.Submit:
		search.preview = nil
		if search.Query() != "" {
			// Restoring a multiline draft can shrink the transcript below the hit.
			search.step(content, 0)
		}
		p.dialog.Dismiss()
		p.config.accept()
	case base.Cancel:
		p.dialog.Dismiss()
	case previousMatch, nextMatch:
		if search.Query() == "" {
			return
		}
		search.bookmark(content)
		delta := 1
		if action == previousMatch {
			delta = -1
		}
		search.step(content, delta)
	}
}

func (p *findDialog) drawFooter(frame scene.Frame, theme kit.Theme, glyphs kit.Glyphs) {
	search, content := p.config.target()
	shown := findFooter{revision: p.field.Revision(), review: p.prompts.shortcut()}
	width := shown.review.draw(frame.View, 0, theme, &shown.controls)
	status, style := "", theme.Accent
	view := content.Layout()
	switch {
	case search.pending(view):
		status = "Searching" + glyphs.Ellipsis
	case search.problem != nil:
		status, style = "Search failed · "+statusLineText(search.problem.Error()), theme.Danger
	case search.Query() != "":
		if count := content.MatchCount(view); count > 0 {
			status = fmt.Sprintf("%d/%d", content.CurrentMatch(view)+1, count)
		} else {
			status, style = "No matches", theme.Warning
		}
	}
	x := text.Of(status, style).Truncate(width, glyphs.Ellipsis).Draw(frame.View, 0, 0)
	add := func(action keymap.Action, label string) {
		if x > 0 {
			x += 2
		}
		line := text.Of(label, theme.Subtle)
		if x+line.Width() > width {
			return
		}
		area := grid.Area(x, 0, line.Width(), 1)
		shown.controls = append(shown.controls, footerControl{action: action, area: area})
		x += line.Draw(frame.View, x, 0)
	}
	add(base.Submit, "enter keep")
	add(base.Cancel, "esc cancel")
	add(previousMatch, glyphs.Ascending+" prev")
	add(nextMatch, glyphs.Descending+" next")
	p.footer.Stage(frame, shown)
}

func (p *findDialog) click(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok || !mouse.Presses(input.ButtonLeft) {
		return event.Result(false)
	}
	if shown, ok := event.Read(&p.footer); ok && p.dialog.Foreground() && shown.revision == p.field.Revision() {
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

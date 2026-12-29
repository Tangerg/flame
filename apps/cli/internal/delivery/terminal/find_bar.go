package terminal

import (
	"image"
	"strconv"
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
	notices   notices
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
	var columns int
	panel := kit.NewPanel(kit.PanelConfig{
		Scope: quietFrame(theme).Scope(), Content: body.Element(),
		Frame: kit.Frame{Padding: layout.Symmetric(0, 1)},
		Title: func() string { return p.heading(columns-4, theme) },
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
			columns = bounds.Dx()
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

func (b *findBar) show() {
	search, _ := b.config.target()
	b.field.Session().Reset(search.Query())
	b.field.SelectAll()
	b.opener = b.layers.Content().RememberFocus()
	b.layers.Show(b.bar)
	if err := b.field.Element().RequestFocus(); err != nil {
		b.dismiss()
		warnFailed(b.config.notices, "focus the search", err)
	}
}

func (b *findBar) dismiss() {
	if b.layers.Dismiss(b.bar) {
		b.opener.Restore()
		b.opener = scene.FocusBookmark{}
		search, content := b.config.target()
		search.cancelPreview(content)
	}
}

func (b *findBar) handleKey(key input.Key) bool {
	switch {
	case key.Is(input.Esc, 0):
		if key.Transition == input.Press {
			b.do(base.Cancel)
		}
	case key.Is(input.Tab, 0):
		if shown, ok := b.footer.Presented(b.bar); ok && key.Transition == input.Press {
			b.prompts.resumeReview(shown.review)
		}
	case key.Is(input.Enter, 0):
		if key.Transition == input.Press {
			b.do(base.Submit)
		}
	case key.Is(input.F3, 0), key.Is(input.Down, 0), key.Chord() == input.Ctrl.Rune('n'):
		b.do(nextMatch)
	case key.Is(input.F3, input.Shift), key.Is(input.Up, 0), key.Chord() == input.Ctrl.Rune('p'):
		b.do(previousMatch)
	default:
		return false
	}
	return true
}

func (b *findBar) do(action keymap.Action) {
	search, content := b.config.target()
	switch action {
	case base.Submit:
		search.preview = nil
		if search.Query() != "" {
			search.Step(content, 0)
		}
		b.dismiss()
		b.config.accept()
	case base.Cancel:
		b.dismiss()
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

const (
	noMatchLabel   = "No matches"
	shortNoMatches = "0/0"
)

func (d *searchDisplay) position(width int) (string, int) {
	matches := d.count
	if matches > 0 {
		// Keep the adjacent buttons under the pointer when stepping from
		// the first match to the last changes the number of digits.
		total := strconv.Itoa(matches)
		label := strconv.Itoa(d.current+1) + "/" + total
		if full := 2*len(total) + 1; full > len(label) && full <= width {
			label += strings.Repeat(" ", full-len(label))
		}
		return label, matches
	}
	if width < text.Width(noMatchLabel) {
		return shortNoMatches, 0
	}
	return noMatchLabel, 0
}

func (s *readingSearch) countWidth() int {
	if s.display == nil {
		return text.Width(shortNoMatches)
	}
	label, _ := s.display.position(0)
	return text.Width(label)
}

// Keep the controls still while edits change the number of matches.
func (b *findBar) compact(width int) bool {
	needed := text.Width(shortNoMatches+"esc") + controlGap
	if review := b.prompts.shortcut(); review.dialog != nil {
		needed += text.Width("tab "+review.label) + controlGap
	}
	return width < needed
}

func (b *findBar) heading(width int, theme kit.Theme) string {
	if !b.compact(width) {
		return fitPromptLabel(width, " "+b.config.title+" ", " Find ")
	}
	search, _ := b.config.target()
	if search.Query() == "" {
		return " Find "
	}
	count := theme.Glyphs.Ellipsis
	switch {
	case search.problem != nil:
		count = "failed"
	case search.display != nil:
		count, _ = search.display.position(0)
	}
	return fitPromptLabel(width, " Find  "+count+" ", " Find "+count+" ", "Find "+count, count)
}

func (b *findBar) drawFooter(frame scene.Frame, theme kit.Theme) {
	search, _ := b.config.target()
	shown := footerControls{query: search.Query(), review: b.prompts.shortcut()}

	keep := keyHint{key: "enter", label: "keep", action: base.Submit}
	cancel := keyHint{key: "esc", label: "cancel", action: base.Cancel}

	if w, _ := frame.Size(); b.compact(w) {
		width := shown.review.draw(frame.View, theme, text.Width(cancel.key), &shown.controls)
		if cancel.line(theme).Width() > width {
			cancel.label = ""
		}
		keys := frame.View.Sub(grid.Area(0, 0, width, 1))
		shown.controls = append(shown.controls, drawKeyHints(keys, theme, []keyHint{cancel}, keyHint{}, controlGap)...)
		b.footer.Stage(frame, shown)
		return
	}
	// Leave space for a count before deciding whether to show both actions.
	needed := search.countWidth()
	width := shown.review.draw(frame.View, theme, needed+1+text.Width(cancel.key), &shown.controls)
	edge := width - cancel.line(theme).Width()
	keepWidth := keep.line(theme).Width() + controlGap
	room := edge - controlGap
	if room-keepWidth >= needed {
		room -= keepWidth
	}
	status, style := "", theme.Text
	matches := 0
	switch {
	case search.Query() != "" && search.display == nil:
		status = "Searching" + theme.Glyphs.Ellipsis
		if text.Width(status) > room {
			status = theme.Glyphs.Ellipsis
		}
	case search.problem != nil:
		status, style = "could not search: "+statusLineText(search.problem.Error()), theme.Danger
	case search.Query() != "":
		status, matches = search.display.position(room)
		if matches == 0 {
			style = theme.Warning
		}
	}

	// A large count can need the space of either label. Keep Esc reachable.
	line := text.Of(status, style)
	if needed+controlGap > edge {
		cancel.label = ""
		edge = width - cancel.line(theme).Width()
	}
	gap := min(controlGap, max(1, edge-needed))
	used := line.Truncate(max(0, edge-gap), theme.Glyphs.Ellipsis).Draw(frame.View, 0, 0)

	// Stay in place as the count changes. Offer both directions together.
	cancelX := max(0, min(edge, max(text.Width(noMatchLabel), used)+controlGap+keepWidth))
	x := cancelX
	hints := []keyHint{cancel}
	if cancelX-keepWidth >= max(needed, used)+controlGap {
		x = cancelX - keepWidth
		hints = []keyHint{keep, cancel}
		prev := keyHint{key: theme.Glyphs.Ascending, label: "prev", action: previousMatch}
		next := keyHint{key: theme.Glyphs.Descending, label: "next", action: nextMatch}
		if matches > 1 && prev.line(theme).Width()+next.line(theme).Width()+2*controlGap <= edge-cancelX {
			hints = append(hints, prev, next)
		}
	}
	for _, control := range drawKeyHints(frame.View.Sub(grid.Area(x, 0, width-x, 1)), theme, hints, keyHint{}, controlGap) {
		control.area = control.area.Add(image.Pt(x, 0))
		shown.controls = append(shown.controls, control)
	}
	b.footer.Stage(frame, shown)
}

func (b *findBar) click(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok || !mouse.Presses(input.ButtonLeft) {
		return event.Result(false)
	}
	target, _ := event.Read(&b.footer, func(footer footerControls) footerTarget { return footer.at(mouse.Pos) })
	search, _ := b.config.target()
	if !b.bar.FocusedWithin() || !target.current(search.Query()) {
		return event.Result(true)
	}
	if target.action == openReview {
		b.prompts.resumeReview(target.review)
	} else {
		b.do(target.action)
	}
	return event.Result(true)
}

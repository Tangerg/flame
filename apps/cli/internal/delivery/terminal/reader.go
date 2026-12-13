package terminal

import (
	"fmt"
	"image"
	"strings"

	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	readerFind     keymap.Action = "find"
	readerNext     keymap.Action = "next match"
	readerPrevious keymap.Action = "previous match"
	readerCopy     keymap.Action = "copy"
	readerClose    keymap.Action = "close"
)

type readerDocument struct {
	Title    string
	Detail   string
	Sections []toolSection
}

type readerDocumentSource interface {
	readerDocument() readerDocument
	observe(func()) func()
}

type readerTarget struct {
	document readerDocument
	source   readerDocumentSource
}

type readerSelectionGesture struct {
	active bool
}

func (r *readerSelectionGesture) begin() { r.active = true }

func (r *readerSelectionGesture) release() bool {
	owned := r.active
	r.cancel()
	return owned
}

func (r *readerSelectionGesture) cancel() { r.active = false }

type readerPane struct {
	theme     kit.Theme
	glyphs    kit.Glyphs
	syntax    highlight.Renderer
	clipboard base.Clipboard
	keys      *keymap.Map

	content          *base.Transcript
	scroll           *base.Scroll
	selection        *base.Selection
	group            *scene.Group
	body             *scene.Group
	surface          *kit.Transcript
	viewport         scene.Snapshot[image.Point]
	selectionGesture readerSelectionGesture
	search           *readingSearch
	preferredMatch   int
	problem          string
	refreshFailure   string
	title            string
	detail           string

	dismiss         func()
	openSearch      func()
	copyNotice      string
	releaseSource   func()
	observingSource bool
}

func newReaderPane(theme kit.Theme, glyphs kit.Glyphs, syntax highlight.Renderer, clipboard base.Clipboard) *readerPane {
	keys := base.DefaultScrollKeys()
	keys.Bind(readerFind, input.Ctrl.Rune('f'))
	keys.Bind(readerNext, input.Chord{Code: input.F3})
	keys.Bind(readerPrevious, input.Shift.With(input.F3))
	keys.Bind(readerCopy, input.Alt.Rune('c'))
	keys.Bind(readerClose, input.Chord{Code: input.Esc})
	r := &readerPane{
		theme: theme, glyphs: glyphs, syntax: syntax, clipboard: clipboard,
		keys: keys, search: newReadingSearch(), preferredMatch: -1,
	}
	r.body = scene.NewGroup(scene.GroupConfig{Overlay: true, Element: scene.ElementConfig{Key: "reader-body", Focusable: func() bool { return true }, Preview: func(event scene.Event) scene.EventResult {
		if !event.CurrentLayout() {
			return scene.EventResult{}
		}
		handled := r.handleBody(event.Input())
		mouse, pointer := event.Input().(input.Mouse)
		return scene.EventResult{Consumed: handled, Capture: handled && pointer && mouse.Action == input.MouseDown, Focus: handled && pointer && mouse.Action == input.MouseDown}
	}, Handle: func(event scene.Event) scene.EventResult {
		if mouse, ok := event.Input().(input.Mouse); ok && mouse.Action == input.MouseCancel {
			r.handleBody(mouse)
		}
		return scene.EventResult{}
	}, FocusChanged: func(focused bool) {
		if !focused {
			r.selectionGesture.cancel()
		}
	}}})
	r.group = scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Element: scene.ElementConfig{Key: "reader", Preview: func(event scene.Event) scene.EventResult {
		return scene.EventResult{Consumed: r.handleShortcut(event.Input())}
	}}, Items: []scene.Item{
		{Size: layout.Fixed(1), Element: scene.NewElement(scene.ElementConfig{Paint: r.drawHeading})},
		{Size: layout.Flex(1), Element: r.body.Element()},
	}})
	r.resetContent(nil, readerAtTop)
	return r
}

func (r *readerPane) Open(target readerTarget) {
	r.CloseDocument()
	r.copyNotice = ""
	r.Find("")
	if target.source != nil {
		r.observingSource = true
		r.releaseSource = target.source.observe(func() {
			r.replace(target.source.readerDocument(), r.placementFor(readerKeepsPlace))
		})
		r.replace(target.document, r.placementFor(readerAtTop))
		return
	}
	r.replace(target.document, readerAtTop)
}

type readerPlacement uint8

const (
	readerAtTop readerPlacement = iota
	readerKeepsPlace
	readerFollowsEnd
)

func (r *readerPane) placementFor(requested readerPlacement) readerPlacement {
	if r.scroll.FollowingEnd() {
		return readerFollowsEnd
	}
	return requested
}

func (r *readerPane) replace(document readerDocument, placement readerPlacement) {
	r.refreshFailure = ""
	r.title = strings.TrimSpace(document.Title)
	if r.title == "" {
		r.title = "Transcript entry"
	}
	r.detail = strings.TrimSpace(document.Detail)
	var blocks []grid.Drawable
	presentation := blockPresentation{Theme: r.theme, Glyphs: r.glyphs, Syntax: r.syntax}
	for _, section := range document.Sections {
		rendered := renderToolSections(presentation, []toolSection{section}, fullToolDetail)
		for _, block := range rendered {
			blocks = append(blocks, newReaderSectionBlock(r.theme, section.Title, block))
		}
	}
	if len(blocks) == 0 {
		blocks = append(blocks, &kit.Entry{Theme: r.theme, Body: kit.NewParagraph("No content is available for this entry.", r.theme.Text)})
	}
	r.resetContent(blocks, placement)
	r.selection.Clear()

}

func (r *readerPane) resetContent(blocks []grid.Drawable, placement readerPlacement) {
	offset := 0
	if r.content != nil {
		r.interruptSelectionGesture()
		if placement == readerKeepsPlace {
			offset = r.scroll.Offset()
		}
		r.content.Close()
	}
	view := kit.NewTranscript(kit.TranscriptConfig{Behavior: base.TranscriptConfig{Key: "reader-window", MaxItems: max(len(blocks), 1), Keys: r.keys}, Scope: r.theme.Scope(), Glyphs: r.glyphs})
	r.surface, r.content = view, view.Controller()
	r.scroll, r.selection = r.content.Scroll(), r.content.Selection()
	for _, block := range blocks {
		if _, err := r.content.Add(block); err != nil {
			panic(err)
		}
	}
	r.scroll.ToTop()
	switch placement {
	case readerFollowsEnd:
		r.scroll.ToBottom()
	case readerKeepsPlace:
		r.scroll.Reveal(offset, offset+max(r.viewport.Value().Y, 1)-1)
	case readerAtTop:
	}
	view.Element().SetPaint(r.drawBody)
	view.Element().SetFocusable(func() bool { return false })
	if err := r.body.Set(scene.Item{Element: view.Element()}); err != nil {
		panic(err)
	}
}

func (r *readerPane) Element() scene.Element { return r.group.Element() }

func (r *readerPane) drawHeading(frame scene.Frame) {
	kit.Label{Text: r.title, Style: r.theme.Strong, Ellipsis: r.glyphs.Ellipsis}.Draw(frame.View)
	if r.detail != "" {
		kit.Label{Text: r.detail, Style: r.theme.Subtle, Align: layout.End, Ellipsis: r.glyphs.Ellipsis}.Draw(frame.View)
	}
}

func (r *readerPane) drawBody(frame scene.Frame) {
	width, height := frame.Size()
	body := frame.Sub(grid.Area(0, 0, width, max(height-1, 0)))
	r.viewport.Stage(frame, body.Bounds().Size())
	window := r.surface.Draw(body)
	footer := frame.Sub(grid.Area(0, max(height-1, 0), width, min(height, 1)))
	label := r.footerAt(window.Content.Height(), window.BodyFrom-window.Content.StartRow(), max(height-1, 1), width)
	kit.Label{Text: label, Style: r.theme.Subtle, Align: layout.End, Ellipsis: r.glyphs.Ellipsis}.Draw(footer.View)
}

func (r *readerPane) footerAt(total, offset, window, width int) string {
	if r.copyNotice != "" {
		return r.copyNotice
	}
	if r.refreshFailure != "" {
		return r.refreshFailure
	}
	if r.problem != "" {
		return r.problem
	}
	if total <= 0 {
		return "esc close"
	}
	first := min(offset+1, total)
	last := min(offset+window, total)
	percent := min((last*100)/total, 100)
	search := ""
	if r.search.query != "" {
		search = fmt.Sprintf(" · %d matches", r.content.MatchCount(r.content.Layout()))
	}
	full := fmt.Sprintf("rows %d-%d/%d · %d%%%s · ctrl+f search · alt+c copy · esc close", first, last, total, percent, search)
	if text.Width(full) <= width {
		return full
	}
	return fmt.Sprintf("%d%%%s · esc close · ctrl+f find · alt+c copy", percent, search)
}

func (r *readerPane) RefreshFailed(message string) {
	r.refreshFailure = message
}

func (r *readerPane) Handle(event input.Event) bool {
	if r.handleShortcut(event) {
		return true
	}
	if mouse, ok := event.(input.Mouse); ok {
		mouse.Pos.Y--
		return r.handleBody(mouse)
	}
	return r.handleBody(event)
}

func (r *readerPane) handleBody(event input.Event) bool {
	switch event.(type) {
	case input.Paste, input.FocusOut:
		r.interruptSelectionGesture()
	}
	handled := r.content.Handle(event)
	if mouse, ok := event.(input.Mouse); ok {
		bounds := grid.Area(0, 0, r.viewport.Value().X, r.viewport.Value().Y)
		delivered := !bounds.Empty()
		if mouse.Action == input.MouseDown {
			delivered = mouse.Pos.In(bounds)
		}
		r.handleMouse(mouse, handled, delivered)
	}
	return handled
}

func (r *readerPane) handleShortcut(event input.Event) bool {
	key, ok := event.(input.Key)
	if !ok || !key.Down() {
		return false
	}
	r.interruptSelectionGesture()
	r.copyNotice = ""
	action, _ := r.keys.Action(key.Chord())
	switch action {
	case readerFind:
		if r.openSearch != nil {
			r.openSearch()
		}
		return true
	case readerNext:
		r.StepMatch(1)
		return true
	case readerPrevious:
		r.StepMatch(-1)
		return true
	case readerCopy:
		r.copy()
		return true
	case readerClose:
		if r.dismiss != nil {
			r.dismiss()
		}
		return true
	default:
		return false
	}
}

func (r *readerPane) handleMouse(mouse input.Mouse, handled, delivered bool) {
	switch mouse.Action {
	case input.MouseCancel:
		r.interruptSelectionGesture()
	case input.MouseDown:
		if mouse.Button == input.ButtonLeft && handled && delivered {
			r.selectionGesture.begin()
		} else {
			r.interruptSelectionGesture()
		}
	case input.MouseDrag:
		if mouse.Button != input.ButtonLeft || !delivered {
			r.interruptSelectionGesture()
		}
	case input.MouseUp:
		r.releaseSelectionGesture(mouse, delivered)
	case input.WheelUp, input.WheelDown:
		r.interruptSelectionGesture()
	}
}

func (r *readerPane) releaseSelectionGesture(mouse input.Mouse, delivered bool) {
	owned := mouse.Button == input.ButtonLeft && r.selectionGesture.release()
	if mouse.Button != input.ButtonLeft {
		r.interruptSelectionGesture()
	}
	if owned && delivered && r.selection.Active() {
		r.copy()
	}
}

func (r *readerPane) interruptSelectionGesture() {
	r.selectionGesture.cancel()
	r.selection.Done()
}

func (r *readerPane) Closed() { r.CloseDocument(); r.Find("") }

func (r *readerPane) Find(query string) {
	r.problem, r.preferredMatch = "", -1
	r.search.Find(r.content, query)
}

func (r *readerPane) acceptSearch(result readingSearchResult) {
	accepted, err := r.search.accept(r.content, result)
	if err != nil {
		r.problem = "search: " + err.Error()
		return
	}
	if !accepted {
		return
	}
	r.problem = ""
	if len(result.Matches) == 0 {
		return
	}
	index := max(0, min(r.preferredMatch, len(result.Matches)-1))
	if r.preferredMatch < 0 {
		r.content.RevealMatch(index)
	} else {
		r.content.SelectMatch(index)
	}
	r.preferredMatch = index
}

func (r *readerPane) StepMatch(delta int) bool {
	index, ok := stepReadingMatch(r.content, delta)
	if ok {
		r.preferredMatch = index
	}
	return ok
}

func (r *readerPane) ObservingSource() bool {
	return r != nil && r.observingSource
}

func (r *readerPane) copy() {
	layout := r.content.Layout()
	value, err := r.selection.Text(layout)
	if err != nil {
		r.copyNotice = "could not read selection: " + statusLineText(err.Error())
		return
	}
	if value == "" {
		value = copyableRowsText(layout.Rows(layout.StartRow(), layout.Height()))
	}
	if value == "" {
		r.copyNotice = "nothing to copy"
	} else if err := r.clipboard.Copy(value); err != nil {
		r.copyNotice = "copy failed: " + statusLineText(err.Error())
	} else {
		r.copyNotice = "copied reader text · esc close"
	}
}

func (r *readerPane) CloseDocument() {
	r.interruptSelectionGesture()
	release := r.releaseSource
	r.releaseSource = nil
	r.observingSource = false
	if release != nil {
		release()
	}
}

func (r *readerPane) Shutdown() {
	r.CloseDocument()
	r.search.Close()
	r.content.Close()
}

type readerSectionBlock struct {
	theme   kit.Theme
	title   string
	content grid.Drawable
}

var _ text.Projector = (*readerSectionBlock)(nil)

func newReaderSectionBlock(theme kit.Theme, title string, content grid.Drawable) *readerSectionBlock {
	return &readerSectionBlock{theme: theme, title: strings.TrimSpace(title), content: content}
}

func (r *readerSectionBlock) HeightForWidth(width int) int {
	return layout.Sum(r.headingRows(), r.content.HeightForWidth(width), 1)
}

func (r *readerSectionBlock) Draw(view grid.View) {
	width, height := view.Size()
	if width <= 0 || height <= 0 {
		return
	}
	y := r.headingRows()
	if y > 0 {
		view.Text(0, 0, r.title, r.theme.Strong)
	}
	r.content.Draw(view.Sub(grid.Area(0, y, width, max(height-y-1, 0))))
}

func (r *readerSectionBlock) Rows(width int) []text.Row {
	rows := make([]text.Row, 0, r.HeightForWidth(width))
	if r.title != "" {
		rows = append(rows, text.Row{Content: text.Of(r.title, r.theme.Heading)})
	}
	if copyable, ok := r.content.(text.Projector); ok {
		rows = append(rows, copyable.Rows(width)...)
	} else {
		rows = append(rows, make([]text.Row, r.content.HeightForWidth(width))...)
	}
	return append(rows, text.Row{})
}

func (r *readerSectionBlock) headingRows() int {
	if r.title == "" {
		return 0
	}
	return 1
}

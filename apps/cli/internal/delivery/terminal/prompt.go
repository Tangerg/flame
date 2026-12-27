package terminal

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type draftViewport struct {
	shell, field image.Point
	revision     uint64
}

type promptView struct {
	theme      kit.Theme
	box        kit.Box
	composer   *promptComposer
	newEditor  func() completedEditor
	completion *promptCompletion
	interrupts *interruptPrompts
	approvals  *approvalScreens
	transcript *transcriptView
	rows       *scene.Group
	keys       *keymap.Map
	reading    *keymap.Map
	pending    *keymap.Matcher
	focus      *keymap.Map
	model      string
	// missing is the provider that the model needs and that is not connected.
	missing   string
	footer    scene.Snapshot[promptFooter]
	activate  func(keymap.Action)
	read      func(keymap.Action) bool
	multiline bool
	mouse     bool
	actions   func() promptActions
	queue     *queueView
	// The panel above the composer carries the queue whenever it has room.
	queueHidden func() bool
	// waitingBehind counts the sessions behind this one that wait for the user.
	waitingBehind func() int
	notice        string
	stopNotice    func()

	suggestion       scene.Snapshot[shownSuggestion]
	draftPreview     scene.Snapshot[base.EditTarget]
	viewport         *scene.Snapshot[draftViewport]
	hiddenSuggestion base.EditTarget
	paste            *pastePreview
}

func newPromptView(theme kit.Theme, router *keyRouter, composer *promptComposer, options authoring.RunOptions) *promptView {
	p := &promptView{
		viewport: new(scene.Snapshot[draftViewport]),
		theme:    theme, composer: composer, keys: router.application, reading: router.reading, pending: &router.pending, focus: base.DefaultFocusKeys(),
		box: kit.Box{Theme: theme, Frame: kit.Frame{Padding: layout.Symmetric(0, 1)}},
	}
	p.rows = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: composer.Editor.Element()}},
		Element: scene.ElementConfig{
			Autofocus: true,
			Measure:   layout.MeasureRows(p.HeightForWidth),
			Paint:     p.drawPanel,
			Preview:   p.previewEditor,
			Handle:    p.handleFooter,
		},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			editor, _ := p.editorArea(space.Point, p.interrupts.shortcut())
			return []image.Rectangle{editor}
		},
	})
	p.SetOptions(options, "")
	return p
}

func (p *promptView) bindEditor() {
	c := p.composer
	p.completion.present()
	c.stopObserving = c.Controller().Session().Subscribe(func(base.ChangeMap) {
		p.clearNotice()
		p.paste = nil
		c.recall = nil
		c.scheduleDraftPersistence()
	})
}

func (p *promptView) showEditor(draft promptDraft) {
	c := p.composer
	focused := c.Element().FocusedWithin()
	c.stopObserving()
	items := p.rows.Items()
	items[0].Element = draft.editor.Element()
	if err := p.rows.Replace(func(func()) {
		c.completedEditor = draft.editor
	}, scene.GroupItems{Group: p.rows, Items: items}); err != nil {
		panic(err)
	}
	// Edit targets expire on detach.
	p.paste = nil
	p.hiddenSuggestion = base.EditTarget{}
	unchanged := draft.revision == c.Controller().Revision()
	if unchanged && draft.viewport != nil {
		p.viewport = draft.viewport
	} else {
		p.viewport = new(scene.Snapshot[draftViewport])
	}
	if unchanged {
		if draft.foldedPaste != "" {
			p.paste = &pastePreview{target: c.Controller().Target(), label: draft.foldedPaste}
		}
		if draft.suggestionHidden {
			p.hiddenSuggestion = c.Controller().Target()
		}
	}
	p.bindEditor()
	c.cleared()
	if focused {
		if err := c.Element().RequestFocusFirst(); err != nil {
			warnFailed(c.notices, "focus the prompt", err)
		}
	}
}

func (p *promptView) Element() scene.Element { return p.rows.Element() }

// Give the editor and its scroll thumb the same target at the new width.
// Moving the caret itself would split the undo group.
func (p *promptView) reflowDraft(space image.Point) {
	view := p.viewport.Value()
	editor := p.composer.Controller()
	if space == view.shell || editor.Empty() || p.pasteCollapsed() {
		return
	}
	anchor, rows := editor.Cursor(), 1
	// Preserve a manual scroll only within the same revision. Expanding
	// a paste after a resize must reveal the new insertion point.
	if view.revision == editor.Revision() && view.field.X > 0 && view.field.Y > 0 {
		first, fromOK := editor.At(0, 0, view.field.X)
		last, toOK := editor.At(view.field.X-1, view.field.Y-1, view.field.X)
		if fromOK && toOK && (anchor.Compare(first) < 0 || anchor.Compare(last) > 0) {
			anchor, rows = first, composerMaxRows
		}
	}
	// A paste normally ends here. Let the editor reveal its own last row
	// without wrapping the entire paste a second time.
	value := editor.Text()
	if anchor.Compare(draftEnd(value)) == 0 {
		editor.Scroll().ToBottom()
		return
	}
	if densityForShell(space.X, space.Y).usesMinimalPrompt() {
		space.Y = 1
	}
	field, _ := p.editorArea(space, p.interrupts.shortcut())
	width := field.Dx() - text.Width(p.theme.Glyphs.Prompt())
	if width <= 0 {
		return
	}
	lines := make([]text.Line, 0, anchor.Line+1)
	for line := range strings.SplitSeq(value, "\n") {
		lines = append(lines, text.Line{{Text: line}})
		if len(lines) > anchor.Line {
			break
		}
	}
	projection := text.NewLayout(text.LayoutConfig{Lines: lines, Width: width, ReserveCaret: true})
	row := projection.Caret(anchor).Y
	editor.Scroll().Reveal(row, row+rows-1)
}

func (p *promptView) HeightForWidth(width int) int {
	if rows := p.readingRows(); rows > 0 {
		return rows
	}
	overhead := p.box.Overhead()
	return layout.Sum(p.editorRows(max(width-overhead.X, 0)), overhead.Y)
}

func (p *promptView) editorRows(width int) int {
	if p.pasteCollapsed() || p.transcript.Focused() {
		return 1
	}
	return p.composer.Editor.HeightForWidth(width)
}

// A pending decision keeps its own edge and controls. Otherwise, reading
// needs only a position and, when there is a draft, a way back to it.
func (p *promptView) readingRows() int {
	if !p.transcript.Focused() || p.interrupts.parked() {
		return 0
	}
	if p.composer.Controller().Empty() {
		return 1
	}
	return 2
}

func (p *promptView) SetOptions(options authoring.RunOptions, missingProvider string) {
	p.model, p.missing = modelLabel(options), missingProvider
}

func (p *promptView) flash(label string, duration time.Duration) {
	p.clearNotice()
	p.notice = label
	p.stopNotice = p.composer.after(duration, func() {
		p.notice, p.stopNotice = "", nil
		p.Element().Invalidate()
	})
	p.Element().Invalidate()
}

func (p *promptView) clearNotice() {
	if p.stopNotice != nil {
		p.stopNotice()
		p.notice, p.stopNotice = "", nil
		p.Element().Invalidate()
	}
}

func (p *promptView) drawPanel(frame scene.Frame) {
	width, height := frame.Size()
	review := p.interrupts.shortcut()
	reading := height > 0 && height == p.readingRows()
	editor, label := p.editorArea(image.Pt(width, height), review)
	footer := promptFooter{editor: editor, footerControls: footerControls{review: review}}
	total := 0
	if p.pasteCollapsed() {
		footer.paste = p.paste
	} else if !editor.Empty() && !p.transcript.Focused() {
		// Only a visible, overflowing editor takes the wheel. The editor
		// behind a one-line preview can still have a scroll position.
		total = p.editorRows(editor.Dx())
		if total > editor.Dy() {
			footer.scroll = p.composer.Controller().Scroll()
		}
	}
	staged := p.footer.Stage(frame, footer)
	// An unframed editor still needs a way back to a pending review.
	if height < promptPaneMinRows && !reading {
		if label != "" {
			area := grid.Area(editor.Max.X, 0, width-editor.Max.X, 1)
			frame.Text(area.Min.X, 0, label, reviewShortcutStyle(p.theme))
			footer.controls = append(footer.controls, footerControl{action: openReview, area: area})
			staged.Set(footer)
		}
		return
	}
	box := p.box
	box.Theme.Surface = grid.Style{}
	if p.Element().FocusedWithin() {
		box.Title = pendingKeySequenceHint(p.keys, p.pending.Keys())
		box.Theme.Border = quietFrame(p.theme).Accent
	}
	showSearch := false
	switch {
	case box.Title != "":
	case p.notice != "":
		box.Title = p.notice
	case p.transcript.search.Query() != "":
		showSearch = true
	case p.transcript.Focused() && p.transcript.selectedID() != 0:
		t := p.transcript
		box.Title = fmt.Sprintf("Reading %d/%d", t.content.BlockIndex(t.selectedID())+1, t.content.Len())
	case p.composer.recall != nil:
		offset, total := p.composer.recall.Position()
		box.Title = fmt.Sprintf("History %d/%d", total-offset+1, total)
	case p.queue.heading() != "" && p.queueHidden():
		box.Title = p.queue.heading()
	}
	if !showSearch && box.Title == "" && p.composer.Controller().Empty() {
		if count := p.composer.workbench.StashCount(); count > 0 {
			box.Title = countedNoun(count, "stashed prompt")
		}
	}
	if box.Title != "" {
		box.Title = " " + box.Title + " "
	}
	if reading {
		box.Theme.Heading = p.theme.Muted
		box.Border = topRule
		box.Draw(frame.View.Sub(grid.Area(0, 0, width, 1)))
	} else {
		box.Draw(frame.View)
	}
	if footer.scroll != nil && p.composer.Controller().ClipboardError() == nil {
		// Use the existing padding so the thumb never causes another wrap.
		offset := footer.scroll.Resolve(total, editor.Dy())
		drawScrollThumb(frame.View.Sub(grid.Area(editor.Max.X, editor.Min.Y, 1, editor.Dy())), p.theme, total, offset)
	}
	if width >= 5 {
		staged.Set(p.drawFooter(frame, box.Title, showSearch, footer))
	}
}

func (p *promptView) reviewKey() input.Chord {
	if !p.composer.popup.Open() && !p.composer.popup.Pending() && len(p.focus.KeysAfter(base.FocusNext, p.keys)) > 0 {
		return input.Chord{Code: input.Tab}
	}
	// Completion needs Tab, so the request borrows the model picker's key. Leave other bindings intact.
	prev := input.Shift.With(input.Tab)
	if action, _ := p.keys.Action(prev); action == chooseModel || len(p.focus.KeysAfter(base.FocusPrev, p.keys)) > 0 {
		return prev
	}
	return input.Chord{}
}

func (p *promptView) reviewLabel(review reviewShortcut) string {
	if p.transcript.Focused() {
		return firstKey(p.transcript.keys, transcriptPrompt, p.reading) + " " + review.label
	}
	if key := p.reviewKey(); key.Code != 0 {
		return key.String() + " " + review.label
	}
	return review.label
}

func (p *promptView) editorArea(space image.Point, review reviewShortcut) (image.Rectangle, string) {
	if space.Y > 0 && space.Y == p.readingRows() {
		margin := textMargin(space.X)
		return grid.Area(margin, 1, space.X-2*margin, space.Y-1), ""
	}
	if space.Y >= promptPaneMinRows {
		return p.box.InnerRect(space), ""
	}
	if review.dialog == nil {
		return image.Rectangle{Max: space}, ""
	}
	label := " " + p.reviewLabel(review)
	space.X = max(1, space.X-text.Width(label))
	return image.Rectangle{Max: space}, label
}

type footerControl struct {
	action keymap.Action
	area   image.Rectangle
}

func controlAt(controls []footerControl, pos image.Point) keymap.Action {
	for _, control := range controls {
		if pos.In(control.area) {
			return control.action
		}
	}
	return ""
}

type footerControls struct {
	review   reviewShortcut
	query    string
	controls []footerControl
}

// footerTarget has only what its action depends on, because a click during a write
// counts when the old and the new frame give the same one.
type footerTarget struct {
	action keymap.Action
	review reviewShortcut
	query  string
}

func (f footerControls) at(pos image.Point) footerTarget {
	target := footerTarget{action: controlAt(f.controls, pos)}
	switch {
	case target.action == openReview:
		target.review = f.review
	case target.searches():
		target.query = f.query
	}
	return target
}

func (t footerTarget) searches() bool {
	switch t.action {
	case searchTranscript, nextMatch, previousMatch, clearSearch:
		return true
	default:
		return false
	}
}

func (t footerTarget) current(query string) bool { return !t.searches() || t.query == query }

type promptFooter struct {
	footerControls
	editor image.Rectangle
	paste  *pastePreview
	scroll *base.Scroll
}

func (p *promptView) escapeClearsSearch() bool {
	if p.transcript.Focused() {
		return !p.transcript.selection.Active()
	}
	_, _, selected := p.composer.Controller().Selection()
	return !selected && p.composer.recall == nil && !p.composer.popup.Open() && !p.composer.popup.Pending() && p.suggest().suffix == ""
}

func (p *promptView) drawSearchControls(query string, width int, add func(keymap.Action, string, grid.Style)) {
	t := p.transcript
	content := t.content.Layout()
	position := p.theme.Glyphs.Ellipsis
	matches := 0
	if !t.search.Pending(content) {
		matches = t.content.MatchCount(content)
		position = "No matches"
		if t.search.problem != nil {
			position = "Search failed"
		} else if matches > 0 {
			position = fmt.Sprintf("%d/%d", t.content.CurrentMatch(content)+1, matches)
		}
	}
	clear := "clear"
	if p.escapeClearsSearch() {
		clear = "esc clear"
	}
	// Labels have two padding cells and share one intervening border cell.
	const gap = 3
	if width < text.Width(position+clear)+2*gap-1 && clear == "esc clear" {
		clear = "esc"
	}
	room := width + 1 - text.Width(clear) - 2*gap
	label := position
	const prefix = "Find "
	suffix := "  " + position
	if available := room - text.Width(prefix+suffix); available > 0 {
		line := text.Of(statusLineText(query), p.theme.Text)
		label = prefix + line.Truncate(min(width/3, available), p.theme.Glyphs.Ellipsis).String() + suffix
	}
	add(searchTranscript, label, p.theme.Accent)
	if matches > 1 {
		// Once a search is kept the arrows belong to the editor or transcript.
		room -= text.Width(label)
		prevKey, nextKey := firstKey(p.keys, previousMatch), firstKey(p.keys, nextMatch)
		prev, next := prevKey+" prev", nextKey+" next"
		switch {
		case prevKey != "" && nextKey != "" && text.Width(prev+next)+2*gap <= room:
			add(previousMatch, prev, p.theme.Muted)
			add(nextMatch, next, p.theme.Muted)
		case p.mouse && text.Width("prev")+text.Width("next")+2*gap <= room:
			add(previousMatch, "prev", p.theme.Muted)
			add(nextMatch, "next", p.theme.Muted)
		case nextKey != "" && text.Width(next)+gap <= room:
			add(nextMatch, next, p.theme.Muted)
		}
	}
	add(clearSearch, clear, p.theme.Muted)
}

func (p *promptView) drawFooter(frame scene.Frame, title string, showSearch bool, footer promptFooter) promptFooter {
	width, height := frame.Size()
	const inset = 2
	left, right := inset, width-inset
	row := height - 1
	add := func(action keymap.Action, label string, style grid.Style) {
		if action == openReview {
			label = text.Of(label, style).Truncate(max(0, right-left-2), p.theme.Glyphs.Ellipsis).String()
		}
		line := text.Of(" "+label+" ", style)
		if label == "" || line.Width() > right-left {
			return
		}
		area := grid.Area(left, row, line.Width(), 1)
		line.Draw(frame.View, left, row)
		footer.controls = append(footer.controls, footerControl{action: action, area: area})
		left = area.Max.X + 1
	}
	parked := footer.review.dialog != nil
	t := p.transcript
	if showSearch {
		row = 0
		footer.query = t.search.Query()
		p.drawSearchControls(footer.query, right-left, add)
	}
	titleEnd := max(left, inset+text.Width(title)+1)
	row, left = height-1, inset
	if parked {
		if t.Focused() && !showSearch {
			footer.controls = append(footer.controls, footerControl{action: openReview, area: grid.Area(0, 0, width, 1)})
		}
		add(openReview, p.reviewLabel(footer.review), reviewShortcutStyle(p.theme))
	}
	if !t.scroll.FollowingEnd() && t.rowsBelow > 0 {
		label := fmt.Sprintf("%s %d below", p.theme.Glyphs.Descending, t.rowsBelow)
		if key := firstKey(p.keys, scrollBottom); key != "" {
			label += "  " + key
		}
		if height < promptPaneMinRows && text.Width(label)+2 > right-titleEnd {
			label = p.theme.Glyphs.Descending + " latest"
		}
		if x := right - text.Width(label) - 2; !parked && x >= titleEnd {
			row, left = 0, x
			add(scrollBottom, label, p.theme.Accent)
			row, left = height-1, inset
		} else if height >= promptPaneMinRows {
			add(scrollBottom, p.theme.Glyphs.Descending+" latest", p.theme.Accent)
		}
	}
	if height < promptPaneMinRows {
		return footer
	}
	if parked {
		add(openReview, p.interrupts.requestLabel(), p.theme.Text)
	}
	if !parked && !t.Focused() && p.multiline {
		add(toggleMultiline, "Multiline", p.theme.Accent)
	}
	if count := len(p.composer.Controller().Elements()); count > 0 && !parked && !t.Focused() {
		add(manageAttachments, countedNoun(count, attachmentNoun)+format.Separator+firstKey(p.keys, manageAttachments)+" manage", p.theme.Context)
	}
	footer.controls = append(footer.controls, p.drawRunOptions(frame.View, grid.Area(left, row, right-left, 1), !parked)...)
	return footer
}

// The approval mode outlives the model when both do not fit: it decides what
// may run without another question.
func (p *promptView) drawRunOptions(view grid.View, area image.Rectangle, showModel bool) []footerControl {
	const modelMinWidth = 8
	style := p.theme.Muted
	switch p.approvals.current.selected() {
	case "plan", string(protocol.ApprovalModeAuto):
		style = p.theme.Accent
	case string(protocol.ApprovalModeYolo):
		style = p.theme.Warning
	}
	mode := text.Of(" "+p.approvals.current.label(), style)
	separator := text.Of(format.Separator, p.theme.Subtle)
	room := area.Dx() - 1
	if mode.Width() > room {
		return nil
	}
	line, model := mode, text.Of(p.model, p.theme.Muted)
	if p.missing != "" {
		model = text.Of(notConnected(p.missing), p.theme.Warning)
	}
	if space := room - mode.Width() - separator.Width(); showModel && space >= min(modelMinWidth, model.Width()) {
		line = append(append(text.Line{}, mode...), separator...)
		line = append(line, model.Truncate(space, p.theme.Glyphs.Ellipsis)...)
	}
	line = append(line, text.Of(" ", style)...)
	x := area.Max.X - line.Width()
	line.Draw(view, x, area.Min.Y)
	controls := []footerControl{{action: approvalMode, area: grid.Area(x, area.Min.Y, mode.Width()+1, 1)}}
	if line.Width() > mode.Width()+1 {
		controls = append(controls, footerControl{action: chooseModel, area: image.Rect(x+mode.Width()+separator.Width(), area.Min.Y, area.Max.X, area.Min.Y+1)})
	}
	return controls
}

func (p *promptView) previewEditor(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok {
		return event.Result(false)
	}
	if mouse.Action == input.WheelUp || mouse.Action == input.WheelDown {
		scroll, shown := event.Read(&p.footer, func(footer promptFooter) *base.Scroll {
			area := footer.editor
			area.Max.X++
			if mouse.Pos.In(area) {
				return footer.scroll
			}
			return nil
		})
		if !shown || scroll != nil && scroll != p.composer.Controller().Scroll() {
			return event.Result(true)
		}
		if scroll == nil {
			return p.transcript.wheel(event)
		}
		return event.Result(scroll.HandleWheel(mouse))
	}
	if !mouse.Presses(input.ButtonLeft) {
		return event.Result(false)
	}
	type editorSpot struct {
		inside bool
		at     image.Point
		paste  *pastePreview
	}
	spot, _ := event.Read(&p.footer, func(footer promptFooter) editorSpot {
		if !mouse.Pos.In(footer.editor) {
			return editorSpot{}
		}
		return editorSpot{true, mouse.Pos.Sub(footer.editor.Min), footer.paste}
	})
	if !spot.inside {
		return event.Result(false)
	}
	unchanged, folded := event.Read(&p.draftPreview, func(draft base.EditTarget) bool {
		return draft.Current(p.composer.Controller())
	})
	if spot.paste != nil || folded {
		if spot.paste != nil {
			if spot.paste != p.paste || !p.pasteCollapsed() {
				return event.Result(true)
			}
			p.expandPaste()
		} else if !unchanged {
			return event.Result(true)
		}
		if err := p.composer.Controller().Element().RequestFocus(); err != nil {
			warnFailed(p.composer.notices, "focus the prompt", err)
		}
		return event.Result(true)
	}
	suggestion, _ := event.Read(&p.suggestion, func(shown shownSuggestion) promptSuggestion {
		x := spot.at.X - text.Width(p.theme.Glyphs.Prompt())
		if spot.at.Y != 0 || x < shown.start || x >= shown.end {
			return promptSuggestion{}
		}
		return shown.promptSuggestion
	})
	if suggestion.suffix == "" {
		return event.Result(false)
	}
	p.useSuggestion(suggestion)
	return event.Result(true)
}

func (p *promptView) resumeReview() {
	if shown, ok := p.footer.Presented(p.Element()); ok {
		p.interrupts.resumeReview(shown.review)
	}
}

func (p *promptView) handleFooter(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok || !mouse.Presses(input.ButtonLeft) {
		return event.Result(false)
	}
	target, _ := event.Read(&p.footer, func(footer promptFooter) footerTarget { return footer.at(mouse.Pos) })
	if !target.current(p.transcript.search.Query()) {
		return event.Result(true)
	}
	switch {
	case target.action == "":
		return event.Result(false)
	case target.action == openReview:
		p.interrupts.resumeReview(target.review)
	case target.searches() && p.transcript.Focused():
		p.read(target.action)
	default:
		p.activate(target.action)
	}
	return event.Result(true)
}

func firstKey(keys *keymap.Map, action keymap.Action, earlier ...*keymap.Map) string {
	if bindings := keys.KeysAfter(action, earlier...); len(bindings) > 0 {
		return bindings[0].String()
	}
	return ""
}

// quietFrame lets a frame with the keyboard focus only come forward a little.
// The accent color is for a decision that is waiting, and the caret already
// shows where typing goes.
func quietFrame(theme kit.Theme) kit.Theme {
	theme.Accent = theme.Border
	theme.Accent.FG = theme.Border.FG.Blend(theme.Muted.FG, 0.4)
	return theme
}

func topRule(g kit.Glyphs) kit.Border {
	return kit.Border{Top: g.Horizontal, TopLeft: g.Horizontal, TopRight: g.Horizontal}
}

// keyHint names what a key does next. One with an action also answers a click.
type keyHint struct {
	key, label string
	action     keymap.Action
	awaits     bool
	optional   bool // Show only with a usable key and room after the current actions.
}

// line puts the key ahead of its label and both behind the text around them.
func (h keyHint) line(theme kit.Theme) text.Line {
	if h.awaits {
		return text.Of(strings.TrimSpace(h.key+" "+h.label), theme.Accent)
	}
	if h.key == "" {
		if h.optional {
			return nil
		}
		return text.Of(h.label, theme.Muted)
	}
	key := theme.Muted
	key.Attr |= grid.Bold
	return append(text.Of(h.key, key), text.Of(" "+h.label, theme.Subtle)...)
}

// promptHints is the row under the composer as it was drawn. Its reading actions
// apply to the entry selected then.
type promptHints struct {
	entry    *transcriptEntry
	guide    keymap.Action
	controls []footerControl
}

func (p *promptView) drawHints(view grid.View) promptHints {
	width, _ := view.Size()
	hints, guide := p.contextHints(width)
	shown := promptHints{guide: guide.action, controls: drawKeyHints(view, p.theme, hints, guide)}
	if t := p.transcript; t.Focused() {
		shown.entry = t.entries[t.selectedID()]
	}
	return shown
}

func (p *promptView) sessionHint() keyHint {
	if waiting := p.waitingBehind(); waiting > 0 {
		return keyHint{key: firstKey(p.keys, showDashboard), label: countedNoun(waiting, "session") + " waiting", action: showDashboard, awaits: true}
	}
	return keyHint{key: firstKey(p.keys, showShortcuts), label: "shortcuts", action: showShortcuts, optional: true}
}

// controlGap sets facts and keys on one row apart without a divider.
const controlGap = 4

// Leave room for the way back after the primary action. Other keys fill the
// row in order, including when remapped. A guide without a key is a note.
func drawKeyHints(view grid.View, theme kit.Theme, hints []keyHint, guide keyHint) []footerControl {
	width, height := view.Size()
	if height == 0 {
		return nil
	}
	left, right := 0, width
	var controls []footerControl
	draw := func(hint keyHint, x int) int {
		used := hint.line(theme).Draw(view, x, 0)
		if hint.action != "" {
			controls = append(controls, footerControl{action: hint.action, area: grid.Area(x, 0, used, 1)})
		}
		return used + controlGap
	}
	hints = slices.DeleteFunc(hints, func(hint keyHint) bool { return hint.key == "" })
	guideX := width - guide.line(theme).Width()
	if !guide.optional && guideX < width && len(hints) > 0 && hints[0].line(theme).Width()+controlGap <= guideX {
		right = guideX - controlGap
	}
	for index, hint := range hints {
		if index > 0 && left+hint.line(theme).Width() > right {
			break
		}
		left += draw(hint, left)
	}
	if left <= guideX && guideX < width {
		draw(guide, guideX)
	}
	return controls
}

// newKeyHintRow shows what the keys do next. A click on a hint with an action
// runs it. guide may be nil.
func newKeyHintRow(theme kit.Theme, hints func() []keyHint, guide func() keyHint, act func(keymap.Action)) scene.Element {
	var shown scene.Snapshot[[]footerControl]
	return scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) {
			var last keyHint
			if guide != nil {
				last = guide()
			}
			shown.Stage(frame, drawKeyHints(frame.View, theme, hints(), last))
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			action, _ := event.Read(&shown, func(controls []footerControl) keymap.Action {
				return controlAt(controls, mouse.Pos)
			})
			if action == "" {
				return event.Result(false)
			}
			act(action)
			return event.Result(true)
		},
	})
}

// readingHints leads with what only the selected entry offers. The shortcut
// list has every other action, so this row stays short.
func (p *promptView) readingHints() []keyHint {
	t := p.transcript
	var hints []keyHint
	read := func(action keymap.Action, label string) {
		hints = append(hints, keyHint{key: firstKey(t.keys, action, p.reading), label: label, action: action})
	}
	if firstKey(t.keys, toggleFolds, p.reading) != "" {
		hints = append(hints, keyHint{key: "VIM", label: "j/k move"})
	}
	parked, selecting, searching := p.interrupts.parked(), t.selection.Active(), t.search.Query() != ""
	switch {
	case !parked:
		read(transcriptPrompt, "prompt")
	case !searching && !selecting:
		hints = append(hints, keyHint{key: firstKey(p.keys, base.Dismiss), label: "draft"})
	}
	if t.selectedID() == 0 {
		return hints
	}
	if selecting {
		read(base.Copy, "copy")
		read(quoteSelection, "quote")
		return hints
	}
	user, isPrompt := t.userTurn(t.selectedID())
	reusable := isPrompt && user.prompt != ""
	if reusable {
		read(reusePrompt, "reuse")
	}
	if !searching {
		switch t.selectedDisclosure() {
		case disclosureCollapsed:
			read(base.Expand, "expand")
		case disclosureExpanded:
			// Nobody folds away the answer they came to read.
			if _, reply := t.selectedBlock().(*markdownBlock); !reply {
				read(base.Collapse, "collapse")
			}
		}
	}
	if !reusable {
		read(openReader, "read full")
	}
	return hints
}

// The far end of the row normally opens the guide. While previewing or
// selecting, reserve that space for the way back even on a narrow screen.
func (p *promptView) contextHints(width int) ([]keyHint, keyHint) {
	t := p.transcript
	if t.Focused() {
		return p.readingHints(), p.sessionHint()
	}
	if !p.Element().FocusedWithin() {
		return nil, keyHint{}
	}
	key := func(binding keymap.Action, label string) keyHint {
		return keyHint{key: firstKey(p.keys, binding), label: label}
	}
	editor := p.composer.Controller()
	if _, _, selected := editor.Selection(); selected {
		replace, dismiss := key(sendPrompt, "replace with newline"), key(base.Dismiss, "deselect")
		if replace.line(p.theme).Width()+controlGap+dismiss.line(p.theme).Width() > width {
			replace.label = "newline"
		}
		copyHint := keyHint{key: firstKey(editor.Bindings().Map(), base.Copy, p.keys), label: "copy"}
		return []keyHint{replace, copyHint}, dismiss
	}
	if p.composer.popup.Open() {
		return p.completion.hints(), key(base.Dismiss, "dismiss")
	}
	if p.composer.popup.Pending() {
		return []keyHint{key(base.Dismiss, "dismiss")}, findingFiles
	}
	var hints []keyHint
	action := func(binding keymap.Action, label string) { hints = append(hints, key(binding, label)) }
	empty := editor.Empty()
	name, argument, command := p.composer.slashCommand()
	parked := p.interrupts.parked()
	actions := p.actions()
	switch {
	case command:
		if p.completion.commands.acceptsArguments(name, argument) {
			action(sendPrompt, "run")
		}
	case actions.held:
		action(sendPrompt, "continue")
	case !empty && p.missing != "":
		action(sendPrompt, "connect "+p.missing)
	case !empty && actions.deferred:
		action(sendPrompt, "queue")
	case !empty:
		action(sendPrompt, "send")
	case !parked && !actions.preparing && !actions.due:
		if _, ok := p.queue.prompts.Next(); ok {
			action(sendPrompt, "send now")
		}
	}
	if p.pasteCollapsed() {
		keys := editor.Bindings().Map()
		hints = append(hints, keyHint{key: firstKey(keys, base.MoveRight, p.keys), label: "expand"})
		return hints, keyHint{key: firstKey(keys, base.Undo, p.keys), label: "undo paste", optional: true}
	}
	if p.composer.recall != nil {
		if p.composer.stashEditor() == editor {
			action(stashPrompt, "stash preview")
		} else {
			action(stashPrompt, "stash original")
		}
		return hints, key(base.Dismiss, "restore")
	}
	if parked && t.search.Query() == "" && p.suggest().suffix == "" {
		action(base.Dismiss, "read")
	}
	switch {
	case command:
	case empty && len(p.queue.prompts.Waiting) > 0 && p.queueHidden():
		action(manageQueue, "queue")
	case parked:
	case !empty && actions.active && actions.canSteer:
		action(steerPrompt, "steer")
	case !empty:
		if enter, _ := p.keys.Action(input.Chord{Code: input.Enter}); p.multiline || enter == insertNewline {
			action(insertNewline, "newline")
		}
	case p.composer.workbench.StashCount() > 0:
		action(stashPrompt, "restore")
	case !actions.deferred && t.content.Len() > 0:
		if actions.unanswered && p.recallsLastTurn() {
			hints = append(hints, keyHint{key: "up", label: "reuse prompt"})
		}
		hints = append(hints, keyHint{key: firstKey(p.focus, base.FocusNext, p.keys), label: "read"})
	}
	return hints, p.sessionHint()
}

package terminal

import (
	"fmt"
	"image"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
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
	model      modelCaption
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
	notice        promptNotice
	stopNotice    func()

	suggestion       scene.Snapshot[shownSuggestion]
	draftPreview     scene.Snapshot[base.EditTarget]
	hiddenSuggestion base.EditTarget
	paste            *pastePreview
}

func newPromptView(theme kit.Theme, router *keyRouter, composer *promptComposer, options authoring.RunOptions) *promptView {
	p := &promptView{
		theme: theme, composer: composer, keys: router.application, reading: router.reading, pending: &router.pending, focus: base.DefaultFocusKeys(),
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

func (p *promptView) HeightForWidth(width int) int {
	if rows := p.readingRows(); rows > 0 {
		return rows
	}
	overhead := p.box.Overhead()
	width = max(width-overhead.X, 0)
	if cursor := p.composer.recall; cursor != nil {
		// Keep adjacent history choices under the pointer as the preview
		// changes. A folded paste occupies one row in the original draft.
		if _, total := cursor.Position(); total > 1 {
			draft := cursor.Draft()
			rows := 1
			if draft.foldedPaste == "" {
				rows = draft.editor.HeightForWidth(width)
			}
			return layout.Sum(max(2, rows), overhead.Y)
		}
	}
	return layout.Sum(p.editorRows(width), overhead.Y)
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
	p.model, p.missing = composerModel(options, missingProvider), missingProvider
}

type promptNotice struct {
	title           func(int) string
	modelChanged    bool
	receipt, detail string
}

// Preserve the reading position whenever it fits next to a brief confirmation.
func (n promptNotice) readingLabel(position string, room int) string {
	line := n.receipt
	if n.detail != "" && text.Width(n.detail) <= room {
		line = n.detail
	}
	if position == "" {
		return control.FitLabel(room, line)
	}
	if line == "" {
		return control.FitLabel(room, "Reading "+position, position)
	}
	both := position + format.Separator + line
	return control.FitLabel(room, "Reading "+both, both, position+" "+line, line, position)
}

func (p *promptView) flash(label string, duration time.Duration) {
	p.showNotice(promptNotice{title: func(int) string { return label }}, duration)
}

func (p *promptView) showNotice(n promptNotice, duration time.Duration) {
	p.clearNotice()
	p.notice = n
	p.stopNotice = p.composer.after(duration, func() {
		p.notice, p.stopNotice = promptNotice{}, nil
		p.Element().Invalidate()
	})
	p.Element().Invalidate()
}

func (p *promptView) clearNotice() {
	if p.stopNotice != nil {
		p.stopNotice()
		p.notice, p.stopNotice = promptNotice{}, nil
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
			footer.controls = append(footer.controls, control.Target{Action: openReview, Area: area})
			staged.Set(footer)
		}
		return
	}
	box := p.box
	box.Theme.Surface = grid.Style{}
	if p.Element().FocusedWithin() {
		box.Title = pendingKeySequenceHint(p.keys, p.pending.Keys())
		box.Theme.Border = control.QuietFrame(p.theme).Accent
	}
	if box.Title == "" && p.notice.title != nil {
		// Two border cells and a space flank each end of the title.
		box.Title = p.notice.title(width - 6)
	}
	position := ""
	t := p.transcript
	switch {
	case box.Title != "":
	case t.search.Query() != "":
		footer.query = t.search.Query()
	case t.Focused() && t.selectedID() != 0:
		position = fmt.Sprintf("%d/%d", t.content.BlockIndex(t.selectedID())+1, t.content.Len())
	case p.notice.receipt != "":
		// Fit the confirmation beside the reading controls below.
	case p.composer.recall != nil:
		offset, count := p.composer.recall.Position()
		box.Title = fmt.Sprintf("History %d/%d", count-offset+1, count)
		if total > editor.Dy() {
			box.Title += format.Separator + countedNoun(total, "row")
		}
	case p.queue.heading() != "" && p.queueHidden():
		box.Title = p.queue.heading()
	case p.composer.Controller().Empty():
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
		staged.Set(p.drawFooter(frame, box.Title, position, footer))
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

func (p *promptView) reviewLabel(review reviewShortcut, room int) string {
	var key string
	if p.transcript.Focused() {
		key = control.FirstKey(p.transcript.keys, transcriptPrompt, p.reading)
	} else if chord := p.reviewKey(); chord.Code != 0 {
		key = chord.String()
	}
	return review.hint(key, room)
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
	label := " " + p.reviewLabel(review, space.X-2)
	space.X = max(1, space.X-text.Width(label))
	return image.Rectangle{Max: space}, label
}

type footerControls struct {
	review   reviewShortcut
	query    string
	controls []control.Target
}

// footerTarget has only what its action depends on, because a click during a write
// counts when the old and the new frame give the same one.
type footerTarget struct {
	action keymap.Action
	review reviewShortcut
	query  string
}

func (f footerControls) at(pos image.Point) footerTarget {
	target := footerTarget{action: control.ActionAt(f.controls, pos)}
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

func (p *promptView) drawSearchControls(query string, width int, below string, add func(keymap.Action, string, grid.Style)) {
	t := p.transcript
	// Labels have two padding cells and share one intervening border cell.
	const gap = 3
	clearKey := "clear"
	if p.escapeClearsSearch() {
		clearKey = "esc"
	}
	// A one-row reading bar has no lower edge to carry the way back.
	// Reserve it before offering optional keys, in either focus.
	if below != "" {
		minimum := t.search.countWidth() + text.Width(clearKey) + 2*gap - 1
		width = min(width, max(minimum, width-text.Width(below)-gap))
	}
	position := p.theme.Glyphs.Ellipsis
	matches := 0
	switch {
	case t.search.display == nil:
	case t.search.problem != nil:
		position = "Search failed"
	default:
		position, matches = t.search.display.position(width + 1 - text.Width(clearKey) - 2*gap)
	}
	if clearKey == "esc" && width >= text.Width(position+"esc clear")+2*gap-1 {
		clearKey = "esc clear"
	}
	room := width + 1 - text.Width(clearKey) - 2*gap
	label := position
	const prefix = "Find "
	suffix := "  " + position
	if available := room - text.Width(prefix+suffix); available > 0 {
		line := text.Of(reading.OneLine(query), p.theme.Text)
		label = prefix + line.Truncate(min(width/3, available), p.theme.Glyphs.Ellipsis).String() + suffix
	}
	add(searchTranscript, label, p.theme.Accent)
	if matches > 1 {
		// Once a search is kept the arrows belong to the editor or transcript.
		room -= text.Width(label)
		prevKey, nextKey := control.FirstKey(p.keys, previousMatch), control.FirstKey(p.keys, nextMatch)
		prev, next := prevKey+" prev", nextKey+" next"
		switch {
		case prevKey != "" && nextKey != "" && text.Width(prev+next)+2*gap <= room:
			add(previousMatch, prev, p.theme.Muted)
			add(nextMatch, next, p.theme.Muted)
		case p.mouse && text.Width("prev")+text.Width("next")+2*gap <= room:
			add(previousMatch, "prev", p.theme.Muted)
			add(nextMatch, "next", p.theme.Muted)
		case !p.mouse && nextKey != "" && text.Width(next)+gap <= room:
			add(nextMatch, next, p.theme.Muted)
		}
	}
	add(clearSearch, clearKey, p.theme.Muted)
}

func attachmentCount(count, width int) string {
	if count == 0 {
		return ""
	}
	for _, noun := range []string{attachmentNoun, "file"} {
		if label := countedNoun(count, noun); text.Width(label) <= width {
			return label
		}
	}
	return ""
}

func (p *promptView) attachmentControl(count, width int) string {
	label := attachmentCount(count, width)
	if label == "" {
		return ""
	}
	if key := control.FirstKey(p.keys, manageAttachments); key != "" {
		guide := label + format.Separator + key + " manage"
		if text.Width(guide+format.Separator+p.model.full) <= width {
			return guide
		}
	}
	return label
}

func (p *promptView) drawFooter(frame scene.Frame, title, position string, footer promptFooter) promptFooter {
	width, height := frame.Size()
	const inset = 2
	top := grid.Area(inset, 0, width-2*inset, 1)
	margin := max(1, textMargin(width))
	bottom := grid.Area(margin, height-1, width-2*margin, 1)

	add := func(edge *image.Rectangle, action keymap.Action, label string, style grid.Style) bool {
		if action == openReview {
			label = text.Of(label, style).Truncate(max(0, edge.Dx()-2), p.theme.Glyphs.Ellipsis).String()
		}
		line := text.Of(" "+label+" ", style)
		if label == "" || line.Width() > edge.Dx() {
			return false
		}
		area := grid.Area(edge.Min.X, edge.Min.Y, line.Width(), 1)
		line.Draw(frame.View, area.Min.X, area.Min.Y)
		footer.controls = append(footer.controls, control.Target{Action: action, Area: area})
		edge.Min.X = area.Max.X + 1
		return true
	}
	parked := footer.review.dialog != nil
	t := p.transcript
	below := ""
	if !t.scroll.FollowingEnd() && t.endOffset > 0 {
		below = fmt.Sprintf("%s %d", p.theme.Glyphs.Descending, t.endOffset)
	}
	reading := title == "" && footer.query == "" && (position != "" || p.notice.receipt != "")
	switch {
	case footer.query != "":
		reserve := below
		if parked {
			reserve = ""
		}
		p.drawSearchControls(footer.query, top.Dx(), reserve, func(action keymap.Action, label string, style grid.Style) {
			add(&top, action, label, style)
		})
	case title != "":
		top.Min.X += text.Width(title) + 1
	case reading:
		// Save space for a short confirmation even before one arrives.
		top.Min.X += max(text.Width(position), text.Width(clearedSearch)) + 3
	}
	if parked {
		if t.Focused() && footer.query == "" {
			footer.controls = append(footer.controls, control.Target{Action: openReview, Area: grid.Area(0, 0, width, 1)})
		}
		add(&bottom, openReview, p.reviewLabel(footer.review, bottom.Dx()-2), reviewShortcutStyle(p.theme))
	}
	if below != "" {
		count := below + " below"
		label := count
		if key := control.FirstKey(p.keys, scrollBottom); key != "" {
			label += "  " + key
		}
		latest := p.theme.Glyphs.Descending + " latest"
		space := top.Dx()
		if position != "" {
			space = top.Max.X - inset - text.Width("Reading "+position) - 3
		}
		label = control.FitLabel(space-2, label, count, below)
		if x := top.Max.X - text.Width(label) - 2; !parked && label != "" && x >= top.Min.X {
			end := top
			end.Min.X = x
			add(&end, scrollBottom, label, p.theme.Accent)
			top.Max.X = x - 1
		} else if height >= promptPaneMinRows {
			add(&bottom, scrollBottom, latest, p.theme.Accent)
		}
	}
	if reading {
		line := p.notice.readingLabel(position, top.Max.X-inset-2)
		if line != "" {
			frame.Text(inset, 0, " "+line+" ", p.theme.Muted)
		}
		top.Min.X = inset + text.Width(line) + 3
	}
	if height < promptPaneMinRows {
		return footer
	}
	mode := p.approvals.current.label()
	modeWidth := text.Width(" " + mode + " ")
	if parked {
		add(&bottom, openReview, p.interrupts.requestLabel(bottom.Dx()-2), p.theme.Text)
	} else if !t.Focused() {
		// The mode decides what may run without another question. Reserve
		// its label and a border cell before fitting the draft controls.
		draft := bottom
		draft.Max.X -= modeWidth + 1
		count := len(p.composer.Controller().Elements())
		if p.multiline {
			const label = "Multiline"
			room := draft.Dx() - text.Width(" "+label+" ")
			together := room >= 0 && (count == 0 || attachmentCount(count, room-3) != "")
			if together || !add(&top, toggleMultiline, label, p.theme.Accent) {
				add(&draft, toggleMultiline, label, p.theme.Accent)
			}
		}
		add(&draft, manageAttachments, p.attachmentControl(count, draft.Dx()-2), p.theme.Context)
		bottom.Min = draft.Min
	}
	var model string
	if !parked {
		model = p.model.fit(bottom.Dx() - modeWidth - text.Width(format.Separator))
		// A change can borrow spare space, never the search or draft controls.
		if model == "" && p.notice.modelChanged {
			add(&top, chooseModel, p.model.fit(top.Dx()-2), p.theme.Strong)
		}
	}
	footer.controls = append(footer.controls, p.drawRunOptions(frame.View, bottom, mode, model)...)
	return footer
}

func (p *promptView) drawRunOptions(view grid.View, area image.Rectangle, label, model string) []control.Target {
	style := p.theme.Muted
	switch p.approvals.current.selected() {
	case planMode, string(protocol.ApprovalModeAuto):
		style = p.theme.Accent
	case string(protocol.ApprovalModeYolo):
		style = p.theme.Warning
	}
	mode := text.Of(" "+label, style)
	separator := text.Of(format.Separator, p.theme.Subtle)
	if mode.Width()+1 > area.Dx() {
		return nil
	}
	line := mode
	if model != "" {
		modelStyle := p.theme.Muted
		if p.missing != "" {
			modelStyle = p.theme.Warning
		} else if p.notice.modelChanged {
			modelStyle = p.theme.Strong
		}
		line = append(append(text.Line{}, mode...), separator...)
		line = append(line, text.Of(model, modelStyle)...)
	}
	line = append(line, text.Of(" ", style)...)
	x := area.Max.X - line.Width()
	line.Draw(view, x, area.Min.Y)
	controls := []control.Target{{Action: approvalMode, Area: grid.Area(x, area.Min.Y, mode.Width()+1, 1)}}
	if model != "" {
		controls = append(controls, control.Target{Action: chooseModel, Area: image.Rect(x+mode.Width()+separator.Width(), area.Min.Y, area.Max.X, area.Min.Y+1)})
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

func topRule(g kit.Glyphs) kit.Border {
	return kit.Border{Top: g.Horizontal, TopLeft: g.Horizontal, TopRight: g.Horizontal}
}

// promptHints is the row under the composer as it was drawn. Its reading actions
// apply to the entry selected then.
type promptHints struct {
	entry    *transcriptEntry
	guide    keymap.Action
	controls []control.Target
}

func (p *promptView) drawHints(view grid.View) promptHints {
	width, _ := view.Size()
	hints, guide := p.contextHints(width)
	gap := control.HintGap
	if width >= control.CompactColumns {
		gap += 2
	}
	shown := promptHints{guide: guide.Action, controls: control.DrawHints(view, p.theme, hints, guide, gap)}
	if t := p.transcript; t.Focused() {
		shown.entry = t.entries[t.selectedID()]
	}
	return shown
}

func (p *promptView) sessionHint() control.Hint {
	if waiting := p.waitingBehind(); waiting > 0 {
		return control.Hint{Key: control.FirstKey(p.keys, showDashboard), Label: countedNoun(waiting, "session") + " waiting", Action: showDashboard, Awaits: true}
	}
	t := p.transcript
	if p.interrupts.parked() || t.search.Query() != "" || t.selection.Active() || t.Focused() && p.actions().active {
		return control.Hint{}
	}
	return control.OptionalHint(control.FirstKey(p.keys, showShortcuts), "shortcuts", showShortcuts)
}

// readingHints leads with what only the selected entry offers. The shortcut
// list has every other action, so this row stays short.
func (p *promptView) readingHints() []control.Hint {
	t := p.transcript
	var hints []control.Hint
	read := func(action keymap.Action, label string) {
		hints = append(hints, control.Hint{Key: control.FirstKey(t.keys, action, p.reading), Label: label, Action: action})
	}
	if control.FirstKey(t.keys, toggleFolds, p.reading) != "" {
		hints = append(hints, control.Hint{Key: "VIM", Label: "j/k move"})
	}
	parked, selecting, searching := p.interrupts.parked(), t.selection.Active(), t.search.Query() != ""
	switch {
	case !parked:
		read(transcriptPrompt, "prompt")
	case !searching && !selecting:
		hints = append(hints, control.Hint{Key: control.FirstKey(p.keys, base.Dismiss), Label: "draft"})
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
		case disclosureCollapsed, disclosureListed:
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

func (c *promptCompletion) selectionHints(width int, escape keymap.Action) ([]control.Hint, control.Hint) {
	replace := control.Hint{Key: control.FirstKey(c.keys, sendPrompt), Label: "replace with newline", Action: replaceSelection}
	dismiss := control.Hint{Key: control.FirstKey(c.keys, escape), Label: "deselect", Action: base.Dismiss}
	if replace.Line(c.theme).Width()+control.HintGap+dismiss.Line(c.theme).Width() > width {
		replace.Label = "newline"
	}
	if replace.Line(c.theme).Width()+2+dismiss.Line(c.theme).Width() > width {
		dismiss.Label = ""
	}
	keys := c.editor.Controller().Bindings().Map()
	copyHint := control.Hint{Key: control.FirstKey(keys, base.Copy, c.keys), Label: "copy", Action: base.Copy}
	return []control.Hint{replace, copyHint}, dismiss
}

// The far end of the row normally opens the guide. While previewing or
// selecting, reserve that space for the way back even on a narrow screen.
func (p *promptView) contextHints(width int) ([]control.Hint, control.Hint) {
	t := p.transcript
	if t.Focused() {
		return p.readingHints(), p.sessionHint()
	}
	if !p.Element().FocusedWithin() {
		return nil, control.Hint{}
	}
	key := func(binding keymap.Action, label string) control.Hint {
		return control.Hint{Key: control.FirstKey(p.keys, binding), Label: label}
	}
	editor := p.composer.Controller()
	if _, _, selected := editor.Selection(); selected {
		return p.completion.selectionHints(width, base.Dismiss)
	}
	if p.composer.popup.Open() {
		return p.completion.hints(), key(base.Dismiss, "dismiss")
	}
	if p.composer.popup.Pending() {
		return []control.Hint{key(base.Dismiss, "dismiss")}, findingFiles
	}
	var hints []control.Hint
	action := func(binding keymap.Action, label string) { hints = append(hints, key(binding, label)) }
	message, err := p.composer.message()
	if err != nil {
		return []control.Hint{{Label: reading.OneLine(err.Error())}}, p.sessionHint()
	}
	empty, hasInput := message.IsEmpty(), message.HasInput()
	name, argument, command := p.completion.commands.parse(message.Text)
	parked := p.interrupts.parked()
	actions := p.actions()
	switch {
	case command:
		if p.completion.commands.acceptsArguments(name, argument) {
			action(sendPrompt, "run")
		}
	case actions.blocked:
	case actions.held:
		action(sendPrompt, "continue")
	case hasInput && p.missing != "":
		action(sendPrompt, "connect "+p.missing)
	case hasInput && actions.deferred:
		action(sendPrompt, "queue")
	case hasInput:
		action(sendPrompt, "send")
	case !parked && !actions.preparing && !actions.due:
		if _, ok := p.queue.prompts.Next(); ok {
			action(sendPrompt, "send now")
		}
	}
	if p.pasteCollapsed() {
		keys := editor.Bindings().Map()
		hints = append(hints, control.Hint{Key: control.FirstKey(keys, base.MoveRight, p.keys), Label: "expand"})
		return hints, control.OptionalHint(control.FirstKey(keys, base.Undo, p.keys), "undo paste", "")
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
	case command, actions.blocked:
	case empty && len(p.queue.prompts.Waiting) > 0 && p.queueHidden():
		action(manageQueue, "queue")
	case parked:
	case message.HasTextInput() && actions.active && actions.canSteer:
		action(steerPrompt, "steer")
	case !empty:
		if enter, _ := p.keys.Action(input.Chord{Code: input.Enter}); p.multiline || enter == insertNewline {
			action(insertNewline, "newline")
		}
	case p.composer.workbench.StashCount() > 0:
		action(stashPrompt, "restore")
	case !actions.active && !actions.preparing && t.content.Len() > 0:
		if actions.unanswered && p.recallsLastTurn() {
			hints = append(hints, control.Hint{Key: "up", Label: "reuse prompt"})
		}
		hints = append(hints, control.Hint{Key: control.FirstKey(p.focus, base.FocusNext, p.keys), Label: "read"})
	}
	guide := p.sessionHint()
	if guide.Optional && actions.active && hasInput {
		guide = control.Hint{}
	}
	return hints, guide
}

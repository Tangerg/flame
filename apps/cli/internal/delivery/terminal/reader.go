package terminal

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type readerDocument struct {
	Title       string
	Detail      string
	Sections    []toolSection
	body        kit.Stack
	details     *readerDocument
	prose       bool
	live        bool
	alternate   string
	outputLines int
	detailRows  int
	shellAction keymap.Action
	start       readingStart
}

// readingStart is the place in its first section at which a document opens.
type readingStart struct {
	// line counts from 0.
	line  int
	query string
}

type readerTarget interface {
	readerDocument() readerDocument
}

func (d readerDocument) readerDocument() readerDocument { return d }

type readerSectionKey struct {
	title   string
	style   toolSectionStyle
	ordinal int
}

type readerSection struct {
	key    readerSectionKey
	body   grid.Drawable
	change *workspace.FileDiff
}

type readerPane struct {
	scene.Element
	blockPresentation
	sections  map[readerSectionKey]base.BlockID
	changes   map[base.BlockID]workspace.FileDiff
	clipboard base.Clipboard
	keys      *keymap.Map

	content      *base.Transcript
	scroll       *base.Scroll
	selection    *base.Selection
	group        *scene.Group
	surface      *kit.Transcript
	window       base.TranscriptView
	rows         int
	search       readingSearch
	mode         readerMode
	title        func() string
	detail       string
	detailRows   int
	outputLines  int
	prose        bool
	live         bool
	alternate    string
	shellAction  keymap.Action
	confirmShell func(keymap.Action)

	find         *findBar
	prompts      *interruptPrompts
	stack        *control.Stack
	front        func() bool
	close        func()
	toggleSource func()
	backToList   func()
	quote        func(string)
	resume       func()
	metadata     string
	header       scene.Snapshot[readerControls]
	footer       scene.Snapshot[readerControls]

	said           control.Notice
	after          func(time.Duration, func()) func()
	stopCopyNotice func()
	// outdated says why the page no longer follows its source.
	outdated string
}

// readerSelection is what the reader's own actions apply to.
type readerSelection struct {
	content      *base.Transcript
	start, end   base.TextPoint
	first, count int
	hidden       bool
}

func (r *readerPane) selected() readerSelection {
	start, end := r.selection.Range()
	shown := readerSelection{content: r.content, start: start, end: end}
	if !r.selection.Active() {
		return shown
	}
	content := r.window.Content
	// Validate the entire range, including tables between two unchanged
	// endpoints. An empty window asks Oolong for no highlight rectangles.
	if _, err := r.selection.RectsIn(content, 0, 0); err != nil {
		return shown
	}
	first, _ := content.Caret(start)
	last, _ := content.Caret(end)
	shown.first = first.Row - content.StartRow()
	shown.count = last.Row - first.Row + 1
	shown.hidden = last.Row < r.window.BodyFrom || first.Row >= r.window.BodyFrom+r.rows
	return shown
}

type readerControls struct {
	footerControls
	readerSelection
	rows int
}

func newReaderPane(cfg readerSurfaceConfig) *readerPane {
	r := &readerPane{
		blockPresentation: cfg.presentation, clipboard: cfg.loop.Clipboard(),
		keys: readerKeys(), after: cfg.after, stack: cfg.stack, confirmShell: cfg.confirmShell,
	}
	r.group = scene.NewGroup(scene.GroupConfig{
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle { return r.layout(space.Point) },
		Element: scene.ElementConfig{
			Key:     "reader",
			Enabled: func() bool { return !r.find.bar.Alive() },
		},
	})
	r.Element = base.NewShortcuts(base.ShortcutsConfig{Content: r.group.Element(), Keys: r.keys, Do: r.do, First: true}).Element()
	r.resetContent(nil, readerPlacement{})
	return r
}

type readerPlacement struct {
	state    readingPosition
	sections map[readerSectionKey]base.BlockID
}

func (r *readerPane) placement() readerPlacement {
	place := readerPlacement{sections: r.sections}
	// At the top a directory refresh must expose newly prepended entries.
	if r.scroll.Offset() != 0 || r.scroll.FollowingEnd() || r.search.Query() != "" {
		place.state = r.search.Capture(r.content)
	}
	return place
}

// A nil placement refreshes the current view. Opening a document or switching
// between details and output supplies the destination's own reading state.
func (r *readerPane) replace(document readerDocument, placement *readerPlacement) {
	r.outdated = ""
	if placement != nil {
		r.clearCopyNotice()
		r.said = control.Notice{}
	}
	r.detailRows = max(document.detailRows, 2)
	r.detail, r.outputLines = strings.TrimSpace(document.Detail), document.outputLines
	r.prose, r.live, r.alternate = document.prose, document.live, document.alternate
	r.shellAction = document.shellAction
	if placement == nil {
		if r.mode == readerOutput && len(document.body) == 1 {
			if err := r.content.Replace(r.content.FirstBlock(), document.body[0]); err != nil {
				panic(err)
			}
			return
		}
		current := r.placement()
		placement = &current
	}
	var blocks []readerSection
	for index, entry := range document.body {
		blocks = append(blocks, readerSection{key: readerSectionKey{ordinal: index + 1}, body: entry})
	}
	counts := make(map[readerSectionKey]int)
	for _, section := range document.Sections {
		rendered := renderToolSections(r.blockPresentation, []toolSection{section}, fullToolDetail)
		if len(rendered) == 0 {
			continue
		}
		key := readerSectionKey{title: section.Title, style: section.Style}
		counts[key]++
		key.ordinal = counts[key]
		shown := readerSection{key: key, body: newReaderSectionBlock(r.Theme, section, rendered)}
		if section.Style == toolSectionChange {
			shown.change = &section.Change
		}
		blocks = append(blocks, shown)
	}
	if len(blocks) == 0 {
		blocks = append(blocks, readerSection{body: &kit.Entry{Theme: r.Theme, Body: kit.NewParagraph("No content is available for this entry.", r.Theme.Text)}})
	}
	r.resetContent(blocks, *placement)
}

// linesAbove is how much of the text before its start a document shows.
const linesAbove = 5

func (r *readerPane) startAt(start readingStart) {
	if line := start.line - linesAbove; line > 0 {
		r.content.RestoreReading(base.ReadingAnchor{Point: base.TextPoint{Position: text.Position{Line: line}}}, r.content.FirstBlock())
	}
	if start.query != "" {
		r.Find(start.query)
		r.search.startLine = start.line
	}
}

func (r *readerPane) resetContent(blocks []readerSection, placement readerPlacement) {
	r.sections = make(map[readerSectionKey]base.BlockID, len(blocks))
	r.changes = make(map[base.BlockID]workspace.FileDiff)
	if r.content != nil {
		r.content.Close()
	}
	view := kit.NewTranscript(kit.TranscriptConfig{
		Behavior: base.TranscriptConfig{
			Key: "reader-window", MaxItems: max(len(blocks), 1), Keys: r.keys,
			Gesture: r.handleGesture,
		},
		Scope: reading.SearchedTheme(r.Theme).Scope(),
	})
	r.surface, r.content = view, view.Controller()
	r.scroll, r.selection = r.content.Scroll(), r.content.Selection()
	targets := make(map[base.BlockID]base.BlockID, len(blocks))
	for _, block := range blocks {
		item, err := r.content.Add(block.body)
		if err != nil {
			panic(err)
		}
		r.sections[block.key] = item.ID()
		if block.change != nil {
			r.changes[item.ID()] = *block.change
		}
		if id, ok := placement.sections[block.key]; ok {
			targets[id] = item.ID()
		}
	}
	r.search.preview.remap(targets)
	r.search.problem = nil
	if !r.search.Restore(r.content, placement.state, targets) {
		r.scroll.ToTop()
	}
	if err := r.group.Set(
		scene.Item{Element: view.Element(), Paint: r.drawBody},
		// Both rows use matches and progress from the body in this frame.
		scene.Item{Element: scene.NewElement(scene.ElementConfig{Paint: r.drawHeading, Handle: r.clickControls(&r.header)})},
		scene.Item{Element: scene.NewElement(scene.ElementConfig{Paint: r.drawFooter, Handle: r.clickControls(&r.footer)})},
		scene.Item{Element: scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
			control.DrawNotice(frame.View, r.notice(frame.Bounds().Dx()))
		}})},
	); err != nil {
		panic(err)
	}
}

// layout keeps the title, the text and the keys where the conversation has its
// own, so reading an entry in full does not move the page around it.
func (r *readerPane) layout(space image.Point) []image.Rectangle {
	margin, edge, gap := textMargin(space.X), pageMargin(space.Y), 0
	if space.Y > shortShellHeight {
		gap = 1
	}
	page := image.Rect(margin, edge, space.X-margin, space.Y-edge)
	heading, body, footer, said := page, page, page, page
	title, _ := r.heading(page.Dx())
	heading.Max.Y = min(page.Min.Y+title.HeightForWidth(page.Dx()), page.Max.Y)
	footer.Min.Y = max(page.Max.Y-1, heading.Max.Y)
	body.Min.Y = heading.Max.Y + gap
	if r.find.bar.Alive() {
		body.Max.Y = page.Max.Y - findBarHeight - gap
		return []image.Rectangle{body, heading, {}, {}}
	}
	said.Max.Y = footer.Min.Y
	rows := r.notice(page.Dx()).HeightForWidth(page.Dx())
	said.Min.Y = max(said.Max.Y-rows, min(body.Min.Y+1, said.Max.Y))
	if rows <= gap {
		gap -= rows
	}
	body.Max.Y = max(said.Min.Y-gap, min(body.Min.Y+1, said.Min.Y))
	return []image.Rectangle{body, heading, footer, said}
}

// notice takes the gap above the keys when it fits there, which keeps the text
// in place.
func (r *readerPane) notice(width int) reading.Marked {
	shown := r.said
	switch {
	case !shown.Empty():
	case r.outdated != "":
		shown = control.NewWarning(r.outdated)
	case r.search.problem != nil && !r.search.Pending(r.window.Content):
		shown = control.NewWarning("could not search this page: " + r.search.problem.Error())
	case r.stopCopyNotice != nil:
		// A wrapped confirmation could move the selected row outside the viewport.
		return reading.NewMarked(nil, control.FitLabel(width, copiedToClipboard, "copied"), r.Theme.Muted)
	}
	return shown.Paragraph(r.Theme, "", r.Theme.Text)
}

func (r *readerPane) Tell(message string) { r.say(control.NewNotice(message)) }

func (r *readerPane) Warn(message string) { r.say(control.NewWarning(message)) }

func (r *readerPane) clearCopyNotice() {
	if r.stopCopyNotice != nil {
		r.stopCopyNotice()
		r.stopCopyNotice = nil
		r.group.Element().Invalidate()
	}
}

func (r *readerPane) say(latest control.Notice) {
	r.clearCopyNotice()
	r.said = latest
	r.group.Element().Invalidate()
}

// Details follow the title until they need rows of their own. Output always
// keeps one row: a growing line count must not push down the text being read.
func (r *readerPane) heading(width int) (kit.Stack, int) {
	oneRow := r.detail == "" || r.mode == readerOutput ||
		text.Width(r.title())+control.HintGap+text.Width(r.detail) <= width && !strings.Contains(r.detail, "\n")
	if oneRow {
		line, _ := r.titleWith(text.Of(reading.OneLine(r.detail), r.Theme.Subtle), width)
		return kit.Stack{kit.Split{Start: line}}, line.Width()
	}
	name, detail := kit.NewParagraph(r.title(), r.Theme.Strong), kit.NewParagraph(r.detail, r.Theme.Subtle)
	name.MaxRows, name.Ellipsis = 2, r.Theme.Glyphs.Ellipsis
	detail.MaxRows, detail.Ellipsis = r.detailRows, r.Theme.Glyphs.Ellipsis
	return kit.Stack{name, detail}, width
}

// titleWith returns the column at which the note beside the title starts.
func (r *readerPane) titleWith(note text.Line, width int) (text.Line, int) {
	title, ellipsis := text.Of(r.title(), r.Theme.Strong), r.Theme.Glyphs.Ellipsis
	if note.Width() == 0 {
		return title.Truncate(width, ellipsis), width
	}
	title = title.Truncate(max(width-control.HintGap-note.Width(), width/3), ellipsis)
	gap := text.Of(strings.Repeat(" ", control.HintGap), grid.Style{})
	at := title.Width() + control.HintGap
	return slices.Concat(title, gap, note.Truncate(max(0, width-at), ellipsis)), at
}

func (r *readerPane) drawHeading(frame scene.Frame) {
	width, height := frame.Size()
	title, used := r.heading(width)
	header := r.drawKeptSearch(frame.View, width-used-control.HintGap)
	if len(header.controls) > 0 {
		width = header.controls[0].Area.Min.X - control.HintGap
	}
	if passed := r.passedHeading(); passed != nil && height == 1 {
		line, at := r.titleWith(passed, width)
		line.Draw(frame.View, 0, 0)
		header.readerSelection = r.selected()
		header.controls = append(header.controls, control.Target{Action: previousHeading, Area: grid.Area(at, 0, line.Width()-at, 1)})
	} else {
		title.Draw(frame.View)
	}
	r.header.Stage(frame, header)
	// A growing line count must never displace the command or its search controls.
	if r.outputLines > 0 {
		count := text.Of(format.Separator+countedNoun(r.outputLines, "line"), r.Theme.Subtle)
		if used+count.Width() <= width {
			count.Draw(frame.View, used, 0)
		}
	}
}

// A kept query can share the title without taking a row from the document.
// Keep the two directions together and leave room to clear the search.
func (r *readerPane) drawKeptSearch(view grid.View, room int) readerControls {
	query := r.search.Query()
	if query == "" || r.find.bar.Alive() || r.selection.Active() || room <= 0 {
		return readerControls{}
	}
	width, _ := view.Size()
	search := r.searchHint(query, width, width/3)
	clearHint := control.Hint{Key: control.FirstKey(r.keys, clearSearch), Label: "clear", Action: clearSearch}
	used := search.Line(r.Theme).Width() + control.HintGap + clearHint.Line(r.Theme).Width()
	if used > room {
		return readerControls{}
	}
	hints := []control.Hint{search}
	// A command changes status at handoff and exit. Keep its step buttons
	// in the footer instead of moving them between rows under the pointer.
	if r.mode != readerOutput {
		steps, extra := r.matchSteps(room-used, control.HintGap)
		hints = append(hints, steps...)
		used += extra
	}
	shown := readerControls{footerControls: footerControls{query: query}, readerSelection: r.selected()}
	x := width - used
	for _, hint := range append(hints, clearHint) {
		x += hint.Draw(view, r.Theme, x, &shown.controls) + control.HintGap
	}
	return shown
}

func (r *readerPane) matchSteps(room, gap int) ([]control.Hint, int) {
	if r.search.display == nil || r.search.display.count < 2 || r.search.problem != nil {
		return nil, 0
	}
	prev := control.Hint{Key: control.FirstKey(r.keys, previousMatch), Label: "prev", Action: previousMatch}
	next := control.Hint{Key: control.FirstKey(r.keys, nextMatch), Label: "next", Action: nextMatch}
	used := prev.Line(r.Theme).Width() + next.Line(r.Theme).Width() + 2*gap
	if used > room {
		return nil, 0
	}
	return []control.Hint{prev, next}, used
}

func (r *readerPane) drawBody(frame scene.Frame) {
	_, r.rows = frame.Size()
	r.window = r.surface.Draw(frame)
	r.search.shown(frame, r.content, r.window, r.rows, r.Theme)
}

func reviewShortcutStyle(theme kit.Theme) grid.Style {
	return theme.Strong.Merge(theme.Accent)
}

// Anchor the review at the right edge and leave the reader its essential keys.
func (s reviewShortcut) draw(view grid.View, theme kit.Theme, reserve int, controls *[]control.Target) int {
	width, _ := view.Size()
	if s.dialog == nil {
		return width
	}
	label := s.hint("tab", max(text.Width("tab"), width-reserve-1))
	line := text.Of(label, reviewShortcutStyle(theme))
	x := max(0, width-line.Width())
	line.Draw(view, x, 0)
	*controls = append(*controls, control.Target{Action: openReview, Area: grid.Area(x, 0, width-x, 1)})
	gap := min(control.HintGap, max(1, x-reserve))
	return max(0, x-gap)
}

func (r *readerPane) drawFooter(frame scene.Frame) {
	if r.stack.DrawRepeat(frame.View, r.front()) {
		r.footer.Stage(frame, readerControls{rows: r.rows})
		return
	}
	header := r.header.Candidate(frame)
	shown := readerControls{footerControls{review: r.prompts.shortcut(), query: r.search.Query()}, r.selected(), r.rows}
	closing := control.Hint{Key: control.FirstKey(r.keys, base.Close), Label: "close", Action: base.Close}
	matchWidth := 0
	if r.selection.Active() {
		closing.Label = "clear"
	} else if shown.query != "" && header.query == "" {
		matchWidth = text.Width(control.FirstKey(r.keys, searchTranscript)+" ") + r.search.countWidth()
	}
	// A kept search needs a way back to the query even beside a review.
	closeWidth := closing.Line(r.Theme).Width()
	reserve := closeWidth
	if matchWidth > 0 {
		reserve = max(reserve, text.Width(closing.Key)+control.HintGap/2+matchWidth)
	}
	width := shown.review.draw(frame.View, r.Theme, reserve, &shown.controls)
	gap, closeRoom := control.HintGap, width
	if matchWidth > 0 {
		gap = min(control.HintGap, max(1, width-text.Width(closing.Key)-matchWidth))
		closeRoom -= gap + matchWidth
	}
	if closeWidth > closeRoom {
		closing.Label = ""
	}
	hints, guide := r.hints(shown, header, width, gap, closing)
	keys := frame.View.Sub(grid.Area(0, 0, width, 1))
	shown.controls = append(shown.controls, control.DrawHints(keys, r.Theme, hints, guide, gap)...)
	r.footer.Stage(frame, shown)
}

// The right edge describes the current position and offers a way back to
// a hidden selection or to the live tail.
func (r *readerPane) progress(shown readerControls, room int) control.Hint {
	content := r.window.Content
	total := content.Height()
	last := min(r.window.BodyFrom-content.StartRow()+shown.rows, total)
	switch {
	case r.selection.Active():
		return r.selectionGuide(shown, last, room)
	case !r.live:
		if total <= shown.rows {
			return control.Hint{}
		}
		// Reaching 100% should not push a neighboring button out of view.
		label := fmt.Sprintf("%3d%%", last*100/total)
		if len(label) > room {
			label = strings.TrimSpace(label)
		}
		return control.Hint{Label: label}
	case r.scroll.FollowingEnd():
		return control.Hint{Label: "live"}
	}

	follow := control.Hint{Key: control.FirstKey(r.keys, base.ScrollBottom), Label: "follow", Action: base.ScrollBottom}
	if last >= total {
		if follow.Line(r.Theme).Width() > room {
			follow.Key = ""
		}
		return follow
	}
	// Leave room for all digits so the follow key stays put near the end.
	count := fmt.Sprintf("%*d below", len(strconv.Itoa(total)), total-last)
	if text.Width(count) > room {
		count = fmt.Sprintf("%s %d", r.Theme.Glyphs.Descending, total-last)
	}
	if follow.Line(r.Theme).Width()+control.HintGap+text.Width(count) <= room {
		follow.Label += strings.Repeat(" ", control.HintGap) + count
	} else {
		follow.Key, follow.Label = "", count
	}
	return follow
}

func (r *readerPane) selectionGuide(shown readerControls, last, room int) control.Hint {
	label := countedNoun(shown.count, "row")
	switch {
	case shown.count == 0:
		label = selectionChanged
		if text.Width(label) > room {
			label = "text changed"
		}
		if text.Width(label) > room {
			label = "changed"
		}
	case shown.hidden && shown.first >= last:
		label += " below"
	case shown.hidden:
		label += " above"
	}
	if r.resume != nil {
		if paused := control.JoinLabels(label, "paused"); text.Width(paused) <= room {
			label = paused
		} else if shown.count > 0 {
			label = "paused"
		}
	}
	if !shown.hidden {
		return control.Hint{Label: label}
	}
	show := control.Hint{Key: control.FirstKey(r.keys, readerSelect), Label: "show " + label, Action: readerSelect}
	if show.Line(r.Theme).Width() > room {
		show.Label = "show"
	}
	return show
}

func (r *readerPane) hints(shown, header readerControls, width, gap int, closing control.Hint) ([]control.Hint, control.Hint) {
	hints := []control.Hint{closing}
	room := max(0, width-closing.Line(r.Theme).Width()-gap)
	progress := func() control.Hint {
		guide := r.progress(shown, room)
		if guide.Line(r.Theme).Width() > room {
			return control.Hint{}
		}
		return guide
	}
	add := func(action keymap.Action, label string) {
		hints = append(hints, control.Hint{Key: control.FirstKey(r.keys, action), Label: label, Action: action})
	}
	if r.selection.Active() {
		if shown.count == 0 {
			return hints, progress()
		}
		if r.quote != nil {
			add(quoteSelection, "quote")
		}
		add(base.Copy, "copy")
		if shown.hidden {
			return hints, progress()
		}
		// The pause indicator must not displace actions on the selected rows.
		if r.resume != nil {
			for _, h := range hints[1:] {
				rest := room - h.Line(r.Theme).Width() - gap
				if rest < text.Width("paused") {
					break
				}
				room = rest
			}
		}
		if shown.review.dialog != nil {
			return hints, progress()
		}
		return append(hints, control.Hint{Key: r.keyPair(base.ScrollUp, base.ScrollDown), Label: "extend"}), progress()
	}
	showQuery := shown.query != "" && header.query == ""
	if showQuery {
		search := r.searchHint(shown.query, room, width/3)
		hints = append(hints, search)
		room = max(0, room-search.Line(r.Theme).Width()-gap)
	}
	stepsAt := len(hints)
	if showQuery {
		add(clearSearch, "clear")
	}
	if r.shellAction == stopShell {
		add(stopShell, "stop")
	} else if r.shellAction == releaseShell && shown.query == "" {
		add(releaseShell, "discard")
	}
	guide := progress()
	// Long command titles can leave room for the query but neither direction.
	// Reserve the live controls and offer both steps on the same row.
	if shown.query != "" && !slices.ContainsFunc(header.controls, func(c control.Target) bool { return c.Action == nextMatch }) {
		space := room + gap
		if size := guide.Line(r.Theme).Width(); size > 0 {
			space -= size + min(gap, control.HintGap/2)
		}
		for _, h := range hints[stepsAt:] {
			space -= h.Line(r.Theme).Width() + gap
		}
		steps, _ := r.matchSteps(space, gap)
		hints = slices.Insert(hints, stepsAt, steps...)
	}
	if r.toggleSource != nil && r.alternate != "" {
		add(openSource, r.alternate)
	}
	if r.backToList != nil {
		add(backToList, "list")
	}
	if shown.query == "" {
		add(searchTranscript, "find")
	}
	add(readerSelect, "select")
	if shown.query == "" && !r.live && r.shellAction == "" && shown.review.dialog == nil {
		add(base.Copy, "copy")
	}
	if r.severalHeadings() {
		hints = append(hints, control.Hint{Key: r.keyPair(previousHeading, nextHeading), Label: "section"})
	}
	return hints, guide
}

func (r *readerPane) searchHint(query string, room, maxQuery int) control.Hint {
	hint := control.Hint{Key: control.FirstKey(r.keys, searchTranscript), Action: searchTranscript}
	room -= text.Width(hint.Key + " ")
	switch {
	case r.search.display == nil:
		hint.Label = "finding"
		if text.Width(hint.Label) > room {
			hint.Label = r.Theme.Glyphs.Ellipsis
		}
	case r.search.problem != nil:
		hint.Label = "failed"
	default:
		hint.Label, _ = r.search.display.position(room)
	}
	if limit := min(maxQuery, room-text.Width(hint.Label)-2); limit > 0 {
		shown := text.Of(reading.OneLine(query), grid.Style{}).Truncate(limit, r.Theme.Glyphs.Ellipsis)
		hint.Label = shown.String() + "  " + hint.Label
	}
	return hint
}

func (r *readerPane) keyPair(one, other keymap.Action) string {
	return control.FirstKey(r.keys, one) + "/" + control.FirstKey(r.keys, other)
}

func (r *readerPane) RefreshFailed(message string) {
	r.outdated = message
	r.group.Element().Invalidate()
}

func (r *readerPane) Find(query string) {
	r.clearSelection()
	r.search.begin(r.content, query)
}

func (r *readerPane) copy() {
	layout := r.content.Layout()
	value, err := r.selection.Text(layout)
	if err != nil {
		warnFailed(r, "copy", err)
		return
	}
	switch {
	case r.selection.Active():
	case len(r.changes) > 0:
		value = r.changedText(layout)
	default:
		value = strings.TrimRight(layout.Text(), "\n")
	}
	r.copyValue(value)
}

// changedText writes the marks of changed source, which its rows leave out.
func (r *readerPane) changedText(layout base.TranscriptLayout) string {
	var out strings.Builder
	for _, id := range r.content.BlockIDs() {
		if change, ok := r.changes[id]; ok {
			out.WriteString(patchText(change))
		} else if part, _ := layout.BlockText(id); part != "" {
			out.WriteString(strings.TrimRight(part, "\n") + "\n")
		}
	}
	return out.String()
}

func (r *readerPane) copyValue(value string) {
	if value == "" {
		r.Tell("there is nothing to copy")
	} else if err := r.clipboard.Copy(value); err != nil {
		warnFailed(r, "copy", err)
	} else {
		r.clearCopyNotice()
		r.stopCopyNotice = r.after(control.NoticeTime, func() {
			r.stopCopyNotice = nil
			r.group.Element().Invalidate()
		})
		r.group.Element().Invalidate()
	}
}

func (r *readerPane) Shutdown() {
	r.content.Close()
}

func newReaderSectionBlock(theme kit.Theme, section toolSection, content []grid.Drawable) titledBlock {
	var blocks kit.Stack
	if section.Title != "" {
		blocks = append(blocks, section.heading(theme, theme.Strong))
	}
	return titledBlock{append(append(blocks, content...), kit.Gap(1)), section.Title}
}

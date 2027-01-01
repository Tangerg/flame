package terminal

import (
	"image"
	"math"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	minimumTranscriptRetain = 4
	keepLoadedHistory       = math.MaxInt
)

type transcriptView struct {
	blockPresentation

	surface         *kit.Transcript
	content         *base.Transcript
	scroll          *base.Scroll
	page            *reading.Page
	wheelRows       input.WheelAccumulator
	selection       *base.Selection
	pane            *scene.Group
	reader          *readerSurface
	headerTurn      turnChoice
	headerColumns   int
	search          readingSearch
	retain          int
	trimmed         bool
	earlier         func()
	details         bool
	clipboard       base.Clipboard
	entries         map[base.BlockID]*transcriptEntry
	onCopy          func(error)
	openOutput      func(*transcriptEntry)
	keys            *keymap.Map
	tools           map[string]liveTool
	textStreams     map[string]*liveText
	history         transcriptHistory
	activeToolGroup *toolEntry
	media           *transcriptMedia
	// endOffset counts rows past the bottom edge. Negative values are empty rows.
	endOffset int
}

const (
	transcriptPrompt keymap.Action = "prompt"
	previousTurn     keymap.Action = "previous-turn"
	nextTurn         keymap.Action = "next-turn"
	previousTurnTop  keymap.Action = "previous-turn-top"
	nextTurnTop      keymap.Action = "next-turn-top"
	halfPageUp       keymap.Action = "half-page-up"
	halfPageDown     keymap.Action = "half-page-down"
	copyMetadata     keymap.Action = "copy-metadata"
	quoteSelection   keymap.Action = "quote-selection"
	reusePrompt      keymap.Action = "reuse-prompt"
	toggleFolds      keymap.Action = "toggle-folds"
	openSource       keymap.Action = "open-markdown-source"
)

type liveTool struct {
	previewID string
	offset    int
	frozen    bool
	*toolEntry
	index int
}

type liveText struct {
	previewID string
	offset    int
	frozen    bool
	document  *content.StreamDocument
	block     *markdownBlock
	entry     *transcriptEntry
	id        base.BlockID
	onChange  func()
}

type toolEntry struct {
	id    base.BlockID
	runID string
	block *toolBlock
}

func (t *transcriptView) toggleAll(action keymap.Action) entryDisclosure {
	next := disclosureCollapsed
	var entries []base.BlockID
	for index := range t.content.Len() {
		id := t.content.ItemAt(index).ID()
		entry := t.entries[id]
		if _, tool := entry.content.(*toolBlock); action == toggleDetails && !tool {
			continue
		}
		switch entry.disclosure(t.content.Layout().Width()) {
		case disclosureFixed:
			continue
		case disclosureCollapsed, disclosureListed:
			next = disclosureExpanded
		}
		entries = append(entries, id)
	}
	if len(entries) == 0 {
		return disclosureFixed
	}
	for _, id := range entries {
		if t.entries[id].setDisclosure(next) {
			t.projectEntry(id)
		}
	}
	if t.Focused() && slices.Contains(entries, t.selectedID()) {
		t.revealSelected()
	}
	t.page.Folded()
	return next
}

func (t *transcriptView) ToggleDetails() string {
	if next := t.toggleAll(toggleDetails); next == disclosureFixed {
		t.details = !t.details
	} else {
		t.details = next == disclosureExpanded
	}
	if t.details {
		return "tool details expanded"
	}
	return "tool details collapsed"
}

func newTranscriptView(look reading.Look, retain int, details bool, media *transcriptMedia) *transcriptView {
	c := &transcriptView{
		blockPresentation: blockPresentation{
			Look: look,
		},
		media:  media,
		retain: max(retain, minimumTranscriptRetain), details: details,
		clipboard: media.runtime.Clipboard(), entries: make(map[base.BlockID]*transcriptEntry),
		tools: make(map[string]liveTool), textStreams: make(map[string]*liveText),
	}
	c.search.folds = c.searchFolds
	c.resetWindow()

	return c
}

// setPage sets a new turn apart by the room around its prompt once the page has
// rows to spare.
func (t *transcriptView) setPage(rows int) {
	margin := pageMargin(rows)
	if t.promptMargin == margin {
		return
	}
	t.promptMargin = margin
	for _, id := range t.content.BlockIDs() {
		if prompt, ok := t.entries[id].content.(*userMessageBlock); ok && prompt.speaker == selfSpeaker {
			prompt.margin = margin
			t.projectEntry(id)
		}
	}
}

func (t *transcriptView) mount(pane *scene.Group) {
	t.pane = pane
	if err := pane.Set(scene.Item{Element: t.surface.Element(), Paint: t.Draw}); err != nil {
		panic(err)
	}
}

func (t *transcriptView) wheel(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok || mouse.Action != input.WheelUp && mouse.Action != input.WheelDown {
		return event.Result(false)
	}
	t.page.By(t.wheelRows.Accumulate(mouse))
	if mouse.Action == input.WheelUp {
		t.atStart()
	}
	return event.Result(true)
}

func (t *transcriptView) Draw(frame scene.Frame) {
	columns, height := frame.Size()
	window := t.surface.Draw(frame.Sub(grid.Area(0, 0, columns, t.page.Rows())))
	t.page.Shown(image.Pt(columns, height))
	t.headerTurn, t.headerColumns = t.pinnedTurn(window), columns
	t.endOffset = window.Content.EndRow() - window.BodyFrom - height
	t.search.shown(frame, t.content, window, height, t.Theme)
	if !t.scroll.FollowingEnd() && window.Content.Width() > transcriptEntryInset {
		theme := t.Theme
		theme.Glyphs.ScrollThumb = theme.Glyphs.ScrollTrack
		drawScrollThumb(frame.View.Sub(grid.Area(columns-1, 0, 1, height)), theme,
			window.Content.Height(), window.BodyFrom-window.Content.StartRow())
	}
	t.paintSelectionMarker(window)
}

func drawScrollThumb(view grid.View, theme kit.Theme, total, offset int) {
	_, height := view.Size()
	theme.Glyphs.ScrollTrack, theme.Muted = kit.CellGlyph{}, theme.Subtle
	bar := kit.Scrollbar{Total: total, Window: height, Offset: offset, Theme: theme}
	keepTint(view, func() { bar.Draw(view) })
}

// keepTint draws in one column on the background that is there, such as the band
// of a prompt.
func keepTint(column grid.View, draw func()) {
	_, height := column.Size()
	tints := make([]grid.Style, height)
	for row := range tints {
		if cell, ok := column.CellAt(0, row); ok {
			tints[row].BG = cell.Style.BG
		}
	}
	draw()
	for row, tint := range tints {
		column.MergeStyle(0, row, tint)
	}
}

func (t *transcriptView) paintSelectionMarker(window base.TranscriptView) {
	if !t.keepsSelection() {
		return
	}
	id, current := t.content.Current()
	if !current {
		return
	}
	visible := window.VisibleBlock(id)
	if visible.Empty() || window.Content.Width() <= transcriptEntryInset {
		return
	}
	style := t.Theme.Subtle
	if t.Focused() {
		style = t.Theme.Accent
	}
	top, _, _ := window.Content.Extent(id)
	first := max(visible.Min.Y, top+t.entries[id].lead.rows()-window.BodyFrom)
	rail := window.Body.Sub(grid.Area(0, first, 1, visible.Max.Y-first))
	keepTint(rail, func() {
		for row := range visible.Max.Y - first {
			rail.Text(0, row, t.Theme.Glyphs.Vertical.String(), style)
		}
	})
}

func (t *transcriptView) Focus(has bool) {
	if has {
		t.ensureSelection()
	} else {
		t.selection.Done()
	}
	t.surface.Element().Invalidate()
}

func (t *transcriptView) Focused() bool { return t.pane != nil && t.pane.Element().Focused() }

func (t *transcriptView) keepsSelection() bool {
	if t.Focused() || !t.scroll.FollowingEnd() {
		return true
	}
	// The reader temporarily takes focus. Keep its selected entry across
	// updates without changing whether the underlying viewport follows.
	return t.reader != nil && t.reader.source != nil && t.reader.source == t.entries[t.selectedID()]
}

// Follow growth within the selected entry. Once another entry starts,
// keep the current page so quote and copy still target visible content.
func (t *transcriptView) holdPageForAppend() {
	if t.scroll.FollowingEnd() && t.selectedID() != 0 {
		top := t.scroll.Offset()
		t.scroll.Reveal(top, top)
	}
}

func (t *transcriptView) OnCopy(copied func(error)) { t.onCopy = copied }

func (t *transcriptView) readingHistory() bool { return t.retain == keepLoadedHistory }

func (t *transcriptView) atStart() {
	if t.scroll.Offset() == 0 && t.earlier != nil {
		t.earlier()
	}
}

func (t *transcriptView) Do(action keymap.Action) bool {
	switch action {
	case base.SelectPrev, base.SelectFirst, previousTurn, previousTurnTop, halfPageUp, base.ScrollUp:
		defer t.atStart()
	}
	switch action {
	case base.SelectPrev, base.SelectNext, base.SelectFirst, base.SelectLast:
		previous := t.selectedID()
		if !t.content.Do(action) {
			return false
		}
		t.selection.Clear()
		if action == base.SelectLast || action == base.SelectNext && t.isSelected(previous) {
			t.Follow()
		}
		return true
	case previousTurn, previousTurnTop:
		return t.moveTurn(-1, action == previousTurnTop)
	case nextTurn, nextTurnTop:
		return t.moveTurn(1, action == nextTurnTop)
	case halfPageUp, halfPageDown:
		delta := 1
		if action == halfPageUp {
			delta = -delta
		}
		t.page.HalfPages(delta)
		t.selectVisibleEdge(delta > 0)
		return true
	case base.ScrollUp:
		t.page.By(-1)
		return true
	case base.ScrollDown:
		t.page.By(1)
		return true
	case base.Collapse:
		return t.setSelectedExpanded(false)
	case base.Expand:
		return t.setSelectedExpanded(true)
	case toggleDetails:
		return t.toggleSelected()
	case toggleFolds:
		t.toggleAll(action)
		return true
	case copyMetadata:
		t.copy(t.entries[t.selectedID()].metadata())
		return true
	case base.Copy:
		return t.copySelected()
	}
	return false
}

func transcriptKeys(vim bool) *keymap.Map {
	keys := &keymap.Map{}
	if vim {
		bind := func(key rune, action keymap.Action) {
			keys.Bind(action, input.Chord{Code: input.Character, Rune: key})
		}
		bind('j', base.SelectNext)
		bind('k', base.SelectPrev)
		bind('h', base.Collapse)
		bind('l', base.Expand)
		bind('H', previousTurn)
		bind('L', nextTurn)
		bind('K', previousTurnTop)
		bind('J', nextTurnTop)
		bind('g', base.SelectFirst)
		bind('G', base.SelectLast)
		bind('U', halfPageUp)
		bind('D', halfPageDown)
		keys.Bind(halfPageUp, input.Ctrl.Rune('u'))
		bind('e', toggleDetails)
		bind('E', toggleFolds)
		bind('r', openSource)
		bind('y', base.Copy)
		bind('Y', copyMetadata)
		bind('/', searchTranscript)
		bind('n', nextMatch)
		bind('N', previousMatch)
		bind('i', transcriptPrompt)
	}
	keys.Bind(base.SelectPrev, input.Chord{Code: input.Up})
	keys.Bind(base.SelectNext, input.Chord{Code: input.Down})
	keys.Bind(base.SelectFirst, input.Chord{Code: input.Home})
	keys.Bind(base.SelectLast, input.Chord{Code: input.End})
	keys.Bind(previousTurn, input.Chord{Code: input.Left, Mods: input.Shift})
	keys.Bind(nextTurn, input.Chord{Code: input.Right, Mods: input.Shift})
	keys.Bind(previousTurnTop, input.Alt.With(input.Left))
	keys.Bind(nextTurnTop, input.Alt.With(input.Right))
	keys.Bind(base.ScrollUp, input.Ctrl.Rune('k'))
	keys.Bind(base.ScrollDown, input.Ctrl.Rune('j'))
	keys.Bind(base.Expand, input.Chord{Code: input.Right})
	keys.Bind(base.Collapse, input.Chord{Code: input.Left})
	keys.Bind(toggleDetails, input.Chord{Code: input.Enter})
	keys.Bind(base.Copy, input.Alt.Rune('c'))
	keys.Bind(copyMetadata, input.Alt.Rune('y'))
	keys.Bind(quoteSelection, input.Alt.Rune('q'))
	keys.Bind(reusePrompt, input.Alt.Rune('u'))
	keys.Bind(openSource, input.Alt.Rune('m'))
	keys.Bind(openReader, input.Chord{Code: input.Character, Rune: 'v'})
	keys.Bind(transcriptPrompt, input.Chord{Code: input.Tab})
	keys.Bind(transcriptPrompt, input.Chord{Code: input.Character, Rune: ' '})
	keys.Bind(commandPalette, input.Chord{Code: input.Character, Rune: '?'})
	for _, action := range []keymap.Action{toggleDetails, toggleFolds, openSource, openReader, transcriptPrompt, commandPalette, searchTranscript, base.Copy, copyMetadata, quoteSelection, reusePrompt} {
		keys.SetPressOnly(action, true)
	}
	return keys
}

// Follow takes the reader to the end, from where new rows are followed.
func (t *transcriptView) Follow() {
	if !t.Focused() {
		t.content.ClearCurrent()
	}
	t.page.ToEnd()
}

func (t *transcriptView) Scroll(action keymap.Action) bool {
	switch action {
	case scrollPageUp:
		t.page.Pages(-1)
	case scrollPageDown:
		t.page.Pages(1)
	case scrollTop:
		t.page.ToStart()
	case scrollBottom:
		t.page.ToEnd()
	default:
		return false
	}
	if t.Focused() || t.selectedID() != 0 {
		t.selectVisibleEdge(action == scrollBottom || action == scrollPageDown)
	}
	if action == scrollTop || action == scrollPageUp {
		t.atStart()
	}
	return true
}

func (t *transcriptView) Close() {
	if t != nil {
		t.content.Close()
	}
}

func (t *transcriptView) retire(id base.BlockID) {
	t.trimmed = true
	entry := t.entries[id]
	delete(t.entries, id)
	t.media.release(entry.images)
}

func (t *transcriptView) finishMarkdown(id base.BlockID, block *markdownBlock) {
	entry := t.entries[id]
	if entry == nil {
		return
	}
	images, err := t.media.diagrams(block, func() { t.projectEntry(id) })
	if err != nil {
		block.Report(err)
		t.projectEntry(id)
		return
	}
	entry.images = images
}

func (t *transcriptView) Append(block grid.Drawable) {
	t.sealToolGroup()
	t.append(block)
}

func (t *transcriptView) append(block grid.Drawable) base.BlockID {
	return t.place(t.newEntry(block, entryOrigin{}), settledEntry)
}

type transcriptEntryState uint8

const (
	liveEntry transcriptEntryState = iota + 1
	settledEntry
)

func (t *transcriptView) place(entry *transcriptEntry, state transcriptEntryState) base.BlockID {
	if t.search.Query() != "" {
		entry.searchFolds(true)
	}
	if t.keepsSelection() {
		t.holdPageForAppend()
	} else {
		t.content.ClearCurrent()
	}
	entry.lead = t.leadAt(entry, t.content.Len())
	image, isImage := entry.content.(*inlineImage)
	message, isMessage := entry.content.(*markdownBlock)
	var item *base.TranscriptItem
	var err error
	switch {
	case entry.stream != nil:
		item, err = t.content.AddDocument(entry.stream.document)
	case state == liveEntry:
		item, err = t.content.AddPending(snapshotTranscriptEntry(entry))
	default:
		item, err = t.content.Add(snapshotTranscriptEntry(entry))
	}
	if err != nil {
		panic(err)
	}
	id := item.ID()
	t.entries[id] = entry
	if isImage {
		t.prepareImage(id, image)
	}
	if isMessage && state == settledEntry {
		t.finishMarkdown(id, message)
	}
	return id
}

func (t *transcriptView) projectEntry(id base.BlockID) {
	entry := t.entries[id]
	if entry == nil {
		return
	}
	index := t.content.BlockIndex(id)
	entry.lead = t.leadAt(entry, index)
	t.publishEntry(id, entry)
	// Opening or folding this entry also changes the space under it.
	if index++; index < t.content.Len() {
		nextID := t.content.ItemAt(index).ID()
		next := t.entries[nextID]
		if lead := leadAfter(entry, next); lead != next.lead {
			next.lead = lead
			t.publishEntry(nextID, next)
		}
	}
}

func (t *transcriptView) leadAt(entry *transcriptEntry, index int) entryLead {
	if index == 0 {
		return leadAfter(nil, entry)
	}
	return leadAfter(t.entries[t.content.ItemAt(index-1).ID()], entry)
}

func (t *transcriptView) newEntry(body grid.Drawable, origin entryOrigin) *transcriptEntry {
	entry := &transcriptEntry{content: body, origin: origin, root: t.history.rootOf(origin.run)}
	switch depth := t.history.depth(origin.run); {
	case depth > 0:
		task := t.history.task(origin.run)
		entry.heading = t.workHeading(task)
		entry.subagent = subagent{depth: depth, task: task, caller: t.history[origin.run].SpawnedByItemID}
	case t.history[origin.run] != nil && t.history[origin.run].GoalID != "":
		entry.heading = t.workHeading(goalRoundLabel)
	}
	return entry
}

func (t *transcriptView) workHeading(name string) grid.Drawable {
	heading := append(text.Of(t.Theme.Glyphs.Taken+" ", t.Theme.Muted), text.Of(name, t.Theme.Heading)...)
	return kit.Split{Start: heading, Ellipsis: t.Theme.Glyphs.Ellipsis}
}

func (t *transcriptView) publishEntry(id base.BlockID, entry *transcriptEntry) {
	if stream := entry.stream; stream != nil {
		if err := stream.prepare(stream.document.Refresh()); err != nil {
			panic(err)
		}
		return
	}
	if err := t.content.Replace(id, snapshotTranscriptEntry(entry)); err != nil {
		panic(err)
	}
}

func (t *transcriptView) Reset() {
	t.resetWindow()
	t.trimmed = false
	clear(t.textStreams)
	t.search.begin(t.content, "")
	clear(t.tools)
	t.history = nil
	t.activeToolGroup = nil
}

func (t *transcriptView) JumpToRun(runID string) bool {
	for index := range t.content.Len() {
		id := t.content.ItemAt(index).ID()
		if runID != "" && t.entries[id].origin.run == runID {
			t.selectEntry(id)
			return true
		}
	}
	return false
}

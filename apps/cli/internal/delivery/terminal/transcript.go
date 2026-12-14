package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/scene"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/kit"
)

const minimumTranscriptRetain = 4

type transcriptView struct {
	theme  kit.Theme
	glyphs kit.Glyphs
	look   markdown.Look
	syntax highlight.Renderer

	surface   *kit.Transcript
	content   *base.Transcript
	scroll    *base.Scroll
	selection *base.Selection
	pane      *scene.Group
	order     []transcriptEntryID
	nextEntry transcriptEntryID

	nativeEntries map[base.BlockID]transcriptEntryID
	viewport      scene.Snapshot[int]

	search           transcriptSearch
	retain           int
	details          bool
	clipboard        base.Clipboard
	entrance         grid.Drawable
	entries          map[transcriptEntryID]*transcriptEntry
	press            pointerPress[transcriptPressTarget]
	onCopy           func(error)
	keys             *keymap.Map
	matcher          keymap.Matcher
	tools            map[string]liveTool
	textStreams      map[string]*liveText
	pendingQuestions map[string]trackedQuestion
	history          transcriptHistory
	activeToolGroup  *toolEntry
	images           *terminalImagePresenter
	media            *markdownMedia
	onRenderError    func(error)
	releaseErr       error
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
	toggleFolds      keymap.Action = "toggle-folds"
	openSource       keymap.Action = "open-markdown-source"
	toggleReasoning  keymap.Action = "toggle-reasoning"
)

type liveTool struct {
	*toolEntry
	index int
}

type liveText struct {
	document *content.StreamDocument
	block    *markdownBlock
	id       transcriptEntryID
}

type toolEntry struct {
	id    transcriptEntryID
	runID string
	block *toolBlock
}

func toggleAll[T grid.Drawable](t *transcriptView) entryDisclosure {
	next := disclosureCollapsed
	var entries []transcriptEntryID
	for _, id := range t.order {
		entry := t.entries[id]
		if _, ok := entry.content.(T); !ok {
			continue
		}
		switch entry.disclosure() {
		case disclosureFixed:
			continue
		case disclosureCollapsed:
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
	return next
}

func (t *transcriptView) ToggleDetails() string {
	if next := toggleAll[*toolBlock](t); next == disclosureFixed {
		t.details = !t.details
	} else {
		t.details = next == disclosureExpanded
	}
	if t.details {
		return "tool details expanded"
	}
	return "tool details collapsed"
}

func newTranscriptView(
	theme kit.Theme,
	glyphs kit.Glyphs,
	locale string,
	syntax highlight.Renderer,
	retain int,
	details bool,
	clipboard base.Clipboard,
) *transcriptView {
	c := &transcriptView{
		theme: theme, glyphs: glyphs,
		look: markdownLook(theme, locale, syntax), syntax: syntax,
		search: newTranscriptSearch(), retain: max(retain, minimumTranscriptRetain), details: details,
		clipboard: clipboard, entries: make(map[transcriptEntryID]*transcriptEntry),
		tools: make(map[string]liveTool), textStreams: make(map[string]*liveText),
		pendingQuestions: make(map[string]trackedQuestion),
		history:          newTranscriptHistory(),
	}
	c.resetWindow()

	return c
}

func (t *transcriptView) mount(pane *scene.Group) {
	t.pane = pane
	if err := pane.Set(scene.Item{Element: t.surface.Element()}); err != nil {
		panic(err)
	}
}

func (t *transcriptView) Draw(frame scene.Frame) {
	window := t.surface.Draw(frame)
	_, viewportHeight := frame.Size()
	t.viewport.Stage(frame, viewportHeight)
	t.paintSelectionMarker(window)
	if t.content.Len() == 0 && t.entrance != nil {
		t.entrance.Draw(frame.View)
	}
}

func (t *transcriptView) paintSelectionMarker(window base.TranscriptView) {
	id, current := t.content.Current()
	if !current {
		return
	}
	top, height, ok := window.Content.Extent(id)
	if !ok || window.Content.Width() <= transcriptEntryInset {
		return
	}
	style := t.theme.Subtle
	if t.Focused() {
		style = t.theme.Accent
	}
	visible := window.Body.Visible()
	for row := max(top-window.BodyFrom, visible.Min.Y); row < min(top+height-window.BodyFrom, visible.Max.Y); row++ {
		window.Body.Text(0, row, t.glyphs.Vertical.String(), style)
	}
}

func (t *transcriptView) SetEntrance(entrance grid.Drawable) {
	t.entrance = entrance
	t.surface.Element().Invalidate()
}

func (t *transcriptView) Handle(event input.Event) bool {
	if t.handleKey(event) {
		return true
	}
	handled := t.content.Handle(event)
	mouse, ok := event.(input.Mouse)
	if !ok {
		return handled
	}
	if !handled {
		t.cancelPress(mouse)
		return false
	}
	t.handleMouse(mouse)
	return true
}

func (t *transcriptView) handleKey(event input.Event) bool {
	key, ok := event.(input.Key)
	if !ok || !key.Down() {
		return false
	}
	t.press.cancel()
	if !t.Focused() {
		return false
	}
	if key.Code == input.Esc && t.selection.Active() {
		t.selection.Clear()
		return true
	}
	_, handled := t.matcher.Handle(t.keys, key, t.Focused, t.Do)
	return handled
}

func (t *transcriptView) Focus(has bool) {
	if has {
		t.ensureSelection()
	} else {
		t.matcher.Clear()
		t.press.cancel()
	}
	t.surface.Element().Invalidate()
}

func (t *transcriptView) Focused() bool { return t.pane != nil && t.pane.Element().Focused() }

func (t *transcriptView) keepsSelection() bool { return t.Focused() || !t.scroll.FollowingEnd() }

func (t *transcriptView) OnCopy(copied func(error)) { t.onCopy = copied }

func (t *transcriptView) action(event input.Event) keymap.Action {
	key, ok := event.(input.Key)
	if !ok || !key.Down() {
		return ""
	}
	action, _ := t.keys.ActionFor(key)
	return action
}

func (t *transcriptView) Do(action keymap.Action) bool {
	switch action {
	case base.SelectPrev, base.SelectNext, base.SelectFirst, base.SelectLast:
		atEnd := action == base.SelectNext && len(t.order) > 0 && t.isSelected(t.order[len(t.order)-1])
		if !t.content.Do(action) {
			return false
		}
		t.selection.Clear()
		if action == base.SelectLast || atEnd {
			t.Follow()
		}
		return true
	case previousTurn, previousTurnTop:
		return t.moveTurn(-1, action == previousTurnTop)
	case nextTurn, nextTurnTop:
		return t.moveTurn(1, action == nextTurnTop)
	case halfPageUp, halfPageDown:
		delta := max(1, t.viewport.Value()/2)
		if action == halfPageUp {
			delta = -delta
		}
		t.scroll.By(delta)
		t.selectVisibleEdge(delta > 0)
		return true
	case base.ScrollUp, base.ScrollDown:
		return t.scroll.Do(action)
	case base.Collapse:
		return t.setSelectedExpanded(false)
	case base.Expand:
		return t.setSelectedExpanded(true)
	case toggleDetails:
		return t.toggleSelected()
	case toggleReasoning:
		toggleAll[*markdownBlock](t)
		return true
	case toggleFolds:
		toggleAll[grid.Drawable](t)
		return true
	case copyMetadata:
		t.copyMetadata()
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
	keys.Bind(base.ScrollUp, input.Ctrl.Rune('k'))
	keys.Bind(base.ScrollDown, input.Ctrl.Rune('j'))
	keys.Bind(base.Expand, input.Chord{Code: input.Right})
	keys.Bind(base.Collapse, input.Chord{Code: input.Left})
	keys.Bind(toggleDetails, input.Chord{Code: input.Enter})
	keys.Bind(toggleReasoning, input.Ctrl.Rune('e'))
	keys.Bind(base.Copy, input.Alt.Rune('c'))
	keys.Bind(openSource, input.Alt.Rune('m'))
	keys.Bind(openReader, input.Chord{Code: input.Character, Rune: 'v'})
	keys.Bind(transcriptPrompt, input.Chord{Code: input.Tab})
	keys.Bind(transcriptPrompt, input.Chord{Code: input.Character, Rune: ' '})
	keys.Bind(commandPalette, input.Chord{Code: input.Character, Rune: '?'})
	return keys
}

func (t *transcriptView) Follow() {
	if !t.Focused() {
		t.content.ClearCurrent()
	}
	t.scroll.ToBottom()
}

func (t *transcriptView) Scroll(action keymap.Action) bool {
	if !t.scroll.Do(action) {
		return false
	}
	if t.Focused() || t.selectedID() != 0 {
		t.selectVisibleEdge(action == scrollBottom || action == scrollPageDown)
	}
	return true
}

func (t *transcriptView) Close() {
	if t != nil {
		t.Reset()
		t.content.Close()
		t.search.Close()
	}
}

func (t *transcriptView) releaseEntry(entry *transcriptEntry) {
	if closer, ok := entry.content.(io.Closer); ok {
		if err := closer.Close(); err != nil {
			err = fmt.Errorf("release transcript content: %w", err)
			t.releaseErr = errors.Join(t.releaseErr, err)
			if t.onRenderError != nil {
				t.onRenderError(err)
			}
		}
	}
}

func (t *transcriptView) finishMarkdown(id transcriptEntryID, block *markdownBlock) {
	if entry := t.entries[id]; entry != nil {
		entry.content, entry.settled = block, false
	}
	if t.media != nil && t.media.start(block, func() {
		t.projectEntry(id)
		t.settleEntry(id)
	}) {
		t.projectEntry(id)
		return
	}
	t.projectEntry(id)
	t.settleEntry(id)
}

func (t *transcriptView) Append(block grid.Drawable) {
	t.sealToolGroup()
	t.append(block)
}

func (t *transcriptView) append(block grid.Drawable) transcriptEntryID {
	return t.place(&transcriptEntry{content: block}, settledEntry)
}

type transcriptEntryState uint8

const (
	liveEntry transcriptEntryState = iota + 1
	settledEntry
)

func (t *transcriptView) place(entry *transcriptEntry, state transcriptEntryState) transcriptEntryID {
	if t.nextEntry == ^transcriptEntryID(0) {
		panic("terminal: transcript entry identity exhausted")
	}
	if !t.keepsSelection() {
		t.content.ClearCurrent()
	}
	t.nextEntry++
	id := t.nextEntry
	block := entry.content
	t.entries[id] = entry
	t.order = append(t.order, id)
	entry.settled = state == settledEntry
	if err := t.content.SetMaxItems(max(t.retain, len(t.order))); err != nil {
		panic(err)
	}
	var item *base.TranscriptItem
	var err error
	if entry.document != nil {
		item, err = t.content.AddDocument(entry.document)
	} else {
		item, err = t.content.Add(snapshotTranscriptEntry(entry))
	}
	if err != nil {
		panic(err)
	}
	entry.nativeID = item.ID()
	t.nativeEntries[item.ID()] = id
	if image, ok := block.(*terminalImageBlock); ok {
		t.prepareImage(id, image)
	}
	if state == settledEntry {
		if message, ok := block.(*markdownBlock); ok {
			t.finishMarkdown(id, message)
		}
	}
	return id
}

func (t *transcriptView) entrySettled(id transcriptEntryID) bool {
	entry := t.entries[id]
	return entry != nil && entry.settled
}

func (t *transcriptView) settleEntry(id transcriptEntryID) {
	if entry := t.entries[id]; entry != nil {
		entry.settled = true
	}
}

func (t *transcriptView) projectEntry(id transcriptEntryID) {
	entry := t.entries[id]
	if entry == nil {
		return
	}
	if document := entry.document; document != nil {
		prepared := document.Refresh().Prepare(context.Background(), func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
			return snapshotTranscriptEntry(entry), nil
		})
		if err := document.Accept(prepared); err != nil {
			panic(err)
		}
		return
	}
	if err := t.content.Replace(entry.nativeID, snapshotTranscriptEntry(entry)); err != nil {
		panic(err)
	}
}

func (t *transcriptView) DiscardExcess() {
	finished := 0
	for _, id := range t.order {
		if !t.entrySettled(id) {
			break
		}
		finished++
	}
	excess := finished - t.retain
	if excess <= 0 {
		return
	}
	discarded := slices.Clone(t.order[:excess])
	t.order = slices.Clone(t.order[excess:])
	t.content.DiscardBefore(t.entries[t.order[0]].nativeID)
	for _, id := range discarded {
		delete(t.nativeEntries, t.entries[id].nativeID)
		t.releaseEntry(t.entries[id])
		delete(t.entries, id)
	}
	first := t.firstEntry()
	for key, question := range t.pendingQuestions {
		if question.id < first {
			delete(t.pendingQuestions, key)
		}
	}
}

func (t *transcriptView) Reset() {
	old := t.entries
	t.entries = make(map[transcriptEntryID]*transcriptEntry)
	t.order = nil
	t.resetWindow()
	for _, entry := range old {
		t.releaseEntry(entry)
	}
	clear(t.textStreams)
	t.Find("")
	clear(t.tools)
	clear(t.pendingQuestions)
	t.history.Reset()
	t.activeToolGroup = nil
	t.press.cancel()
}

func (t *transcriptView) firstEntry() transcriptEntryID {
	if len(t.order) == 0 {
		return t.nextEntry + 1
	}
	return t.order[0]
}

func (t *transcriptView) SetRuns(runs []conversation.Run) {
	t.history.ReplaceRuns(runs)
}

func (t *transcriptView) JumpToRun(runID string) bool {
	for _, id := range t.order {
		if runID != "" && t.entries[id].origin.run == runID {
			t.selectEntry(id)
			return true
		}
	}
	return false
}

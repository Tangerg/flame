package terminal

import (
	"context"
	"image"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const clearSearch keymap.Action = "clear-search"

type readingSearch struct {
	base.TranscriptSearch
	preview *searchBookmark
	folds   func(bool)
	problem error
	// Navigation can arrive before the scan. A rescan alone must not
	// change the selected entry.
	selectAfterScan bool
	// Zero starts at the first match.
	startLine int
	// Until the first frame of a new request, the last frame may belong
	// to a different query or to the preview we just canceled.
	request uint64
	reveal  bool
	window  scene.Snapshot[searchWindow]
	// The footer paints before the window commits and can outlive a hidden body.
	display *searchDisplay
}

// searchWindow is what the last frame showed of the content, the last request
// it knew, and whether the current match belongs in it.
type searchWindow struct {
	from, width, rows int
	request           uint64
	match             bool
	display           *searchDisplay
}

// Keep the last count and the paint of the visible matches together while
// Oolong scans an update. Neither navigation nor copying reads this cache.
type searchDisplay struct {
	current, count int
	marks          []searchMark
}

type searchMark struct {
	rect  image.Rectangle
	text  string
	index int
}

func markedTextAt(body grid.View, rect image.Rectangle) string {
	var b strings.Builder
	for x := rect.Min.X; x < rect.Max.X; x++ {
		cell, ok := body.CellAt(x, rect.Min.Y)
		if !ok {
			return ""
		}
		if cell.Blank() {
			b.WriteByte(' ')
		} else {
			b.WriteString(cell.Content())
		}
	}
	return b.String()
}

func (d *searchDisplay) mark(view base.TranscriptView, index int, rect image.Rectangle) {
	span := rect.Sub(image.Pt(0, view.BodyFrom)).Intersect(view.Body.Visible())
	if !span.Empty() {
		d.marks = append(d.marks, searchMark{rect: rect, text: markedTextAt(view.Body, span), index: index})
	}
}

// Only Oolong can translate an old cell range through a soft wrap. The
// temporary range asks for that geometry without touching the user selection.
func (d *searchDisplay) reflow(old base.TranscriptLayout, view base.TranscriptView) *searchDisplay {
	next := &searchDisplay{current: d.current, count: d.count}
	// Join rows of one match before rewrapping. A line break may become
	// a visible space in the wider view.
	for marks := d.marks; len(marks) > 0; {
		first, last := marks[0], marks[0]
		for len(marks) > 0 && marks[0].index == first.index {
			last, marks = marks[0], marks[1:]
		}
		start, ok := old.Hit(base.Point{Row: first.rect.Min.Y, Col: first.rect.Min.X})
		end, found := old.Hit(base.Point{Row: last.rect.Min.Y, Col: last.rect.Max.X - 1})
		var span base.Selection
		if !ok || !found || !span.Set(view.Content, base.TextRange{Start: start.Start, End: end.End}) {
			return nil
		}
		rects, err := span.RectsIn(view.Content, view.BodyFrom, view.BodyFrom+view.Body.Visible().Max.Y)
		if err != nil {
			panic(err)
		}
		for _, rect := range rects {
			next.mark(view, first.index, rect)
		}
	}
	return next
}

// A progress line can be rewritten in place. Check all spans before
// restoring any of them so that a wrapped match can never be half stale.
func (d *searchDisplay) hold(view base.TranscriptView, theme kit.Theme) bool {
	if d == nil {
		return false
	}
	origin := image.Pt(0, view.BodyFrom)
	visible := view.Body.Visible()
	for _, m := range d.marks {
		rect := m.rect.Sub(origin)
		if rect.Overlaps(visible) && markedTextAt(view.Body, rect) != m.text {
			return false
		}
	}
	theme = reading.SearchedTheme(theme)
	for _, m := range d.marks {
		style := theme.Selection
		if m.index == d.current {
			style = theme.Accent
		}
		rect := m.rect.Sub(origin).Intersect(visible)
		for x := rect.Min.X; x < rect.Max.X; x++ {
			view.Body.MergeStyle(x, rect.Min.Y, style)
		}
	}
	return true
}

func (s *readingSearch) requestMatch(reveal bool) {
	s.request++
	s.display = nil
	s.reveal = reveal
}

func (s *readingSearch) keepsMatch(content *base.Transcript) bool {
	last := s.window.Value()
	if last.request != s.request {
		return s.reveal
	}
	// A scroll to the start can request a replacement before the next frame.
	return last.match && !content.Scroll().FollowingEnd() &&
		last.from == content.Layout().StartRow()+content.Scroll().Offset()
}

// Step counts the request, because Oolong forgets the match to go to when the
// text around it changes before the next frame.
func (s *readingSearch) Step(content *base.Transcript, delta int) bool {
	stepped := s.TranscriptSearch.Step(content, delta)
	if stepped {
		s.requestMatch(true)
	}
	return stepped
}

// Rendering can remove control characters and change which occurrences
// are searchable. Resolve the initial line against the displayed matches.
func (s *readingSearch) openAtLine(content *base.Transcript) {
	line := s.startLine
	s.startLine = 0
	layout := content.Layout()
	for index, rect := range content.MatchesIn(layout, layout.StartRow(), layout.EndRow()) {
		if hit, ok := layout.Hit(base.Point{Row: rect.Min.Y, Col: rect.Min.X}); ok && hit.Start.Position.Line == line {
			// Steps taken during the scan already count from the first occurrence.
			s.Step(content, index)
			return
		}
	}
}

func (s *readingSearch) shown(frame scene.Frame, content *base.Transcript, view base.TranscriptView, rows int, theme kit.Theme) {
	window := searchWindow{from: view.BodyFrom, width: view.Content.Width(), rows: rows, request: s.request}
	if s.Pending(view.Content) {
		// Matches are unknown until the scan ends. A resize meanwhile must not
		// cost the match its place, but scrolling away does.
		last := s.window.Value()
		if last.request != s.request {
			window.match = s.reveal
		} else {
			resized := last.width != window.width || last.rows != rows
			window.match = last.match && (resized || last.from == window.from)
			display := last.display
			if display != nil && last.width != window.width {
				display = display.reflow(content.Layout(), view)
			}
			if display.hold(view, theme) {
				window.display = display
			}
		}
	} else if s.Query() != "" {
		current := content.CurrentMatch(view.Content)
		display := &searchDisplay{current: current, count: content.MatchCount(view.Content)}
		for index, rect := range content.MatchesIn(view.Content, window.from, window.from+rows) {
			window.match = window.match || index == current
			display.mark(view, index, rect)
		}
		window.display = display
	}
	s.display = window.display
	s.window.Stage(frame, window)
}

// holdMatch lets a later resize keep the match in view. Oolong forgets that
// intent when the entry around the match grows. A match out of sight stays
// there, and a view that follows the end keeps following it.
func (s *readingSearch) holdMatch(content *base.Transcript) {
	if s.keepsMatch(content) {
		content.RevealMatch(content.CurrentMatch(content.Layout()))
	}
}

// Oolong remembers the occurrence and the text at the top of the page.
// Only the displayed window tells whether the reader had scrolled away.
type readingPosition struct {
	state     base.ReadingState
	match     bool
	startLine int
}

func (s *readingSearch) Capture(content *base.Transcript) readingPosition {
	return readingPosition{state: s.TranscriptSearch.Capture(content), match: s.keepsMatch(content), startLine: s.startLine}
}

func (s *readingSearch) Restore(content *base.Transcript, position readingPosition, targets map[base.BlockID]base.BlockID) bool {
	s.startLine = position.startLine
	s.requestMatch(position.match)
	return s.TranscriptSearch.Restore(content, position.state, targets)
}

// The editor previews results in the real transcript. Only the return point
// survives cancellation, mapped by the same identities as the visible search.
type searchBookmark struct {
	state   readingPosition
	targets map[base.BlockID]base.BlockID
}

func (s *readingSearch) bookmark(content *base.Transcript) {
	if s.preview != nil {
		return
	}
	ids := make(map[base.BlockID]base.BlockID, content.Len())
	for _, id := range content.BlockIDs() {
		ids[id] = id
	}
	s.preview = &searchBookmark{state: s.Capture(content), targets: ids}
}

func (b *searchBookmark) remap(targets map[base.BlockID]base.BlockID) {
	if b == nil {
		return
	}
	for origin, current := range b.targets {
		b.targets[origin] = targets[current]
	}
}

func (s *readingSearch) cancelPreview(content *base.Transcript) {
	before := s.preview
	if before == nil {
		return
	}
	s.preview = nil
	s.problem, s.selectAfterScan = nil, false
	s.Restore(content, before.state, before.targets)
	if s.folds != nil {
		s.folds(s.Query() != "")
	}
}

func (s *readingSearch) begin(content *base.Transcript, query string) {
	query = strings.TrimSpace(query)
	if s.folds != nil && (s.Query() == "") != (query == "") {
		s.folds(query != "")
	}
	s.problem, s.selectAfterScan = nil, false
	s.startLine = 0
	s.requestMatch(query != "")
	s.Find(content, query)
}

func (t *transcriptView) searchFolds(active bool) {
	for _, id := range t.content.BlockIDs() {
		if t.entries[id].searchFolds(active) {
			t.projectEntry(id)
		}
	}
}

func (t *transcriptView) currentMatchBlock() (base.BlockID, int) {
	layout := t.content.Layout()
	current := t.content.CurrentMatch(layout)
	if current < 0 {
		return 0, 0
	}
	var block base.BlockID
	first := 0
	for i, rect := range t.content.MatchesIn(layout, layout.StartRow(), layout.EndRow()) {
		id, _, ok := layout.At(rect.Min.Y)
		if ok && id != block {
			block, first = id, i
		}
		if i == current {
			return block, current - first
		}
	}
	return 0, 0
}

func (e *transcriptEntry) searchFolds(active bool) bool {
	// Oolong indexes displayed rows. Show the full width of each preview
	// line without opening the tool's details or its output reader.
	switch block := e.content.(type) {
	case *toolBlock:
		if block.wrapPreview != active {
			block.wrapPreview = active
			return true
		}
	case *markdownBlock, *userMessageBlock:
		state := e.foldState()
		if active && state == disclosureStreaming {
			return e.setDisclosure(disclosureStreamingSearch)
		}
		if !active && state == disclosureStreamingSearch {
			return e.setDisclosure(disclosureStreaming)
		}
		if active && state == disclosureCollapsed {
			return e.setDisclosure(disclosureSearching)
		}
		if !active && state == disclosureSearching {
			return e.setDisclosure(disclosureCollapsed)
		}
	}
	return false
}

const (
	searchConversation = "search the conversation"
	clearedSearch      = "cleared"
)

type liveSearch struct {
	*findBar
	transcript func() *transcriptView
	tasks      taskRunner
}

func newLiveSearch(stack *control.Stack, theme kit.Theme, tasks taskRunner, shell *shellView, to control.Notices) *liveSearch {
	transcript := func() *transcriptView { return shell.transcript }
	p := &liveSearch{transcript: transcript, tasks: tasks}
	p.findBar = newFindBar(stack, theme, findConfig{
		title: "Find in the conversation", clipboard: transcript().clipboard, notices: to, bounds: shell.bounds,
		target: func() (*readingSearch, *base.Transcript) {
			view := transcript()
			return &view.search, view.content
		},
		accept: func() {
			view := transcript()
			switch {
			case view.search.Query() == "":
				shell.prompt.showNotice(promptNotice{receipt: clearedSearch, detail: "search cleared"}, control.NoticeTime)
			case view.search.problem != nil:
				warnFailed(to, searchConversation, view.search.problem)
			default:
				view.selectSearchMatch()
			}
		},
	})
	return p
}

func (s *liveSearch) find(query string) {
	if query == "" {
		s.show()
		return
	}
	view := s.transcript()
	view.search.begin(view.content, query)
}

func (s *liveSearch) clear() {
	view := s.transcript()
	view.search.begin(view.content, "")
	s.config.accept()
}

func (s *liveSearch) step(delta int) {
	view := s.transcript()
	if view.search.Query() == "" {
		s.show()
	} else if view.search.Step(view.content, delta) {
		view.selectSearchMatch()
	}
}

func (t *transcriptView) selectSearchMatch() {
	if t.search.Pending(t.content.Layout()) {
		t.search.selectAfterScan = true
		return
	}
	if id, _ := t.currentMatchBlock(); id != 0 {
		t.content.SetCurrent(id)
		t.selection.Clear()
	}
}

func (s *liveSearch) listen() {
	view := s.transcript()
	s.tasks.watchSearch(searchOperation, &view.search, func() *base.Transcript { return view.content }, func(update base.SearchUpdate) {
		navigate := update.Initial || view.search.selectAfterScan
		view.search.selectAfterScan = false
		if view.search.preview != nil {
			return
		}
		if update.Err != nil {
			warnFailed(s.config.notices, searchConversation, update.Err)
		} else if navigate {
			view.selectSearchMatch()
		}
	})
}

func (r taskRunner) watchSearch(slot operationSlot, search *readingSearch, current func() *base.Transcript, updated func(base.SearchUpdate)) {
	r.operations.Go(slot, func(ctx context.Context, lease *operationLease) {
		err := search.Watch(ctx, base.SearchWatch{
			Changes:  r.scene.Changes,
			Dispatch: r.dispatch.Dispatch,
			Content: func() *base.Transcript {
				if !r.operations.Current(lease) {
					return nil
				}
				return current()
			},
			Updated: func(update base.SearchUpdate) {
				search.problem = update.Err
				if update.Initial && search.startLine > 0 {
					search.openAtLine(current())
				} else if !update.Initial {
					search.holdMatch(current())
				}
				if updated != nil {
					updated(update)
				}
			},
		})
		r.operations.failDelivery(err)
	})
}

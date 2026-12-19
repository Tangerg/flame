package terminal

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const clearSearch keymap.Action = "clear-search"

// A width or content change invalidates the matches even for the same query.
// Keep the requested movement until Oolong admits a scan for that layout.
type readingSearch struct {
	base.TranscriptSearch
	scanned base.TranscriptLayout
	steps   *int // A queued zero reveals the current match after a view switch.
	preview *searchBookmark
	body    scene.Snapshot[searchWindow]
	folds   func(bool)
	problem error
}

type searchWindow struct{ width, first, end int }

// A terminal resize reaches Oolong before any input handler. Renew the reveal
// before layout so the smaller window can include the hit on its first frame.
func (a *app) prepareSearchResize() error {
	cols, rows := a.loop.Size()
	return a.loop.SetFramePreparation(func(width, height int) (bool, error) {
		if width != cols || height < rows {
			a.transcript.search.revealVisible(a.transcript.content)
			for _, reader := range []*readerSurface{a.reader, a.reviewReader} {
				if reader.dialog.Open() {
					reader.pane.search.revealVisible(reader.pane.content)
				}
			}
		}
		cols, rows = width, height
		return true, nil
	})
}

func (s *readingSearch) revealVisible(content *base.Transcript) {
	if s.steps == nil && s.visibleMatch(content) {
		s.Step(content, 0)
	}
}

func (s *readingSearch) visibleMatch(content *base.Transcript) bool {
	return s.Query() != "" && !content.Scroll().FollowingEnd() && s.body.Value().showsCurrent(content, content.Layout())
}

func (s *readingSearch) stage(frame scene.Frame, window base.TranscriptView) {
	_, rows := window.Body.Size()
	s.body.Stage(frame, searchWindow{window.Content.Width(), window.BodyFrom, window.BodyFrom + rows})
}

func (w searchWindow) showsCurrent(content *base.Transcript, layout base.TranscriptLayout) bool {
	if w.width != layout.Width() {
		return false
	}
	current := content.CurrentMatch(layout)
	for index := range content.MatchesIn(layout, w.first, w.end) {
		if index == current {
			return true
		}
	}
	return false
}

func (s *readingSearch) resize(content *base.Transcript, before, after searchWindow) {
	if s.steps != nil || s.Query() == "" || content.Scroll().FollowingEnd() {
		return
	}
	if before.width == after.width && before.end-before.first <= after.end-after.first {
		return
	}
	// Preserve a visible occurrence, never one the reader already scrolled past.
	if before.showsCurrent(content, s.scanned) && !after.showsCurrent(content, content.Layout()) {
		s.step(content, 0)
	}
}

// The editor previews results in the real transcript. Only the return point
// survives cancellation, mapped by the same identities as the visible search.
type searchBookmark struct {
	state   base.ReadingState
	targets map[base.BlockID]base.BlockID
	steps   *int
}

func (s *readingSearch) bookmark(content *base.Transcript) {
	if s.preview != nil {
		return
	}
	ids := make(map[base.BlockID]base.BlockID, content.Len())
	for _, id := range content.BlockIDs() {
		ids[id] = id
	}
	s.preview = &searchBookmark{state: s.Capture(content), targets: ids, steps: s.restoreSteps(content)}
}

func (s *readingSearch) restoreSteps(content *base.Transcript) *int {
	// A restored top row can push the last visible hit below a resized or
	// refreshed viewport. Don't pull readers back to a hit they scrolled past.
	if s.steps == nil && s.visibleMatch(content) {
		return new(int)
	}
	return s.steps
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
	s.restore(content, before.state, before.targets, before.steps)
	if s.folds != nil {
		s.folds(s.Query() != "")
	}
}

func (s *readingSearch) restore(content *base.Transcript, state base.ReadingState, targets map[base.BlockID]base.BlockID, steps *int) bool {
	s.scanned, s.steps, s.problem = base.TranscriptLayout{}, steps, nil
	return s.Restore(content, state, targets)
}

func (s *readingSearch) begin(content *base.Transcript, query string) {
	query = strings.TrimSpace(query)
	if s.folds != nil && (s.Query() == "") != (query == "") {
		s.folds(query != "")
	}
	s.scanned, s.steps, s.problem = base.TranscriptLayout{}, nil, nil
	s.Find(content, query)
}

func (s *readingSearch) pending(layout base.TranscriptLayout) bool {
	return s.Query() != "" && (s.scanned.Width() == 0 || !s.scanned.SameProjection(layout))
}

func (s *readingSearch) step(content *base.Transcript, delta int) bool {
	if s.pending(content.Layout()) {
		if s.steps != nil {
			delta += *s.steps
		}
		s.steps = &delta
		return true
	}
	return s.Step(content, delta)
}

func matchCount(count int) string {
	if count == 1 {
		return "1 match"
	}
	return fmt.Sprintf("%d matches", count)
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
	// Oolong indexes displayed rows. Tool output stays in its own reader.
	switch e.content.(type) {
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

type liveSearch struct {
	*findBar
	transcript func() *transcriptView
	tasks      taskRunner
}

func newLiveSearch(stack *workspaceScene, theme kit.Theme, glyphs kit.Glyphs, tasks taskRunner, transcript func() *transcriptView, notify func(string)) *liveSearch {
	p := &liveSearch{transcript: transcript, tasks: tasks}
	p.findBar = newFindBar(stack, theme, glyphs, findConfig{
		title: "Find in the live transcript", clipboard: transcript().clipboard, notify: notify,
		target: func() (*readingSearch, *base.Transcript) {
			view := transcript()
			return &view.search, view.content
		},
		accept: func() {
			view := transcript()
			switch {
			case view.search.Query() == "":
				notify("search cleared")
			case view.search.problem != nil:
				notify(fmt.Sprintf("search failed: %v", view.search.problem))
			case !view.search.pending(view.content.Layout()):
				p.reportMatches(view, true)
			}
		},
	})
	return p
}

func (p *liveSearch) find(query string) {
	view := p.transcript()
	view.search.begin(view.content, query)
	p.config.notify("searching for " + query)
}

func (p *liveSearch) clear() {
	view := p.transcript()
	view.search.begin(view.content, "")
	p.config.notify("search cleared")
}

func (p *liveSearch) step(delta int) {
	view := p.transcript()
	if !view.search.step(view.content, delta) {
		p.config.notify("no active search matches")
		return
	}
	if !view.search.pending(view.content.Layout()) {
		p.reportMatches(view, true)
	}
}

func (p *liveSearch) reportMatches(view *transcriptView, navigate bool) {
	projection := view.content.Layout()
	total := view.content.MatchCount(projection)
	label := fmt.Sprintf("%s for %q", matchCount(total), view.search.Query())
	if index := view.content.CurrentMatch(projection); index >= 0 {
		label += fmt.Sprintf(" · match %d/%d", index+1, total)
		if navigate {
			id, _ := view.currentMatchBlock()
			view.content.SetCurrent(id)
			view.selection.Clear()
		}
	}
	p.config.notify(label)
}

func (p *liveSearch) listen() {
	view := p.transcript()
	p.tasks.watchSearch(searchOperation, &view.search, func() *base.Transcript { return view.content }, func(update base.SearchUpdate, navigate bool) {
		if view.search.preview != nil {
			return
		}
		if update.Err != nil {
			p.config.notify(fmt.Sprintf("search failed: %v", update.Err))
		} else {
			p.reportMatches(view, navigate)
		}
	})
}

func (r taskRunner) watchSearch(slot operationSlot, search *readingSearch, current func() *base.Transcript, updated func(base.SearchUpdate, bool)) {
	r.operations.Go(slot, func(ctx context.Context, lease *operationLease) {
		var last searchWindow
		err := search.Watch(ctx, base.SearchWatch{
			Changes:  r.scene.Changes,
			Dispatch: r.dispatch.Dispatch,
			Content: func() *base.Transcript {
				if !r.operations.Current(lease) {
					return nil
				}
				// A growing draft can shorten the viewport without a new scan.
				// Reflow can also move the occurrence after the initial reveal.
				content := current()
				if next := search.body.Value(); next != last {
					search.resize(content, last, next)
					last = next
				}
				return content
			},
			Updated: func(update base.SearchUpdate) {
				content := current()
				search.problem = update.Err
				moved := false
				if update.Err == nil && search.steps != nil {
					moved = search.Step(content, *search.steps) && *search.steps != 0
				}
				first := search.scanned.Width() == 0
				search.scanned, search.steps = content.Layout(), nil
				if updated != nil && (first || moved || update.Err != nil) {
					updated(update, update.Initial || moved)
				}
			},
		})
		r.operations.failDelivery(err)
	})
}

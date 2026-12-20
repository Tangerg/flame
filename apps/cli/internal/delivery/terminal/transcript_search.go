package terminal

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/kit"
)

const clearSearch keymap.Action = "clear-search"

type readingSearch struct {
	base.TranscriptSearch
	preview  *searchBookmark
	folds    func(bool)
	problem  error
	feedback searchFeedback
}

// Only an explicit navigation command should change the active entry.
// A restored search reports its count without taking the reader's selection.
type searchFeedback uint8

const (
	searchQuiet searchFeedback = iota
	searchSummary
	searchNavigate
)

// The editor previews results in the real transcript. Only the return point
// survives cancellation, mapped by the same identities as the visible search.
type searchBookmark struct {
	state   base.ReadingState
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
	s.problem, s.feedback = nil, searchSummary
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
	s.problem, s.feedback = nil, searchQuiet
	s.Find(content, query)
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
			case view.search.Pending(view.content.Layout()):
				view.search.feedback = searchNavigate
			default:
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
	if !view.search.Step(view.content, delta) {
		p.config.notify("no active search matches")
		return
	}
	if view.search.Pending(view.content.Layout()) {
		view.search.feedback = searchNavigate
		return
	}
	p.reportMatches(view, true)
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
	p.tasks.watchSearch(searchOperation, &view.search, func() *base.Transcript { return view.content }, func(update base.SearchUpdate) {
		feedback := view.search.feedback
		view.search.feedback = searchQuiet
		if view.search.preview != nil {
			return
		}
		if update.Err != nil {
			p.config.notify(fmt.Sprintf("search failed: %v", update.Err))
		} else if update.Initial || feedback != searchQuiet {
			p.reportMatches(view, update.Initial || feedback == searchNavigate)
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
				if updated != nil {
					updated(update)
				}
			},
		})
		r.operations.failDelivery(err)
	})
}

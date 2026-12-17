package terminal

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const findPlaceholder = "text"

const clearSearch keymap.Action = "clear-search"

// An action can arrive after a query or document change but before Oolong
// publishes its first scan. Keep the requested movement, never a second cursor.
type readingSearch struct {
	base.TranscriptSearch
	waiting bool
	steps   *int // A queued zero reveals the current match after a view switch.
}

func (s *readingSearch) begin(content *base.Transcript, query string) {
	s.waiting, s.steps = query != "", nil
	s.Find(content, query)
}

func (s *readingSearch) step(content *base.Transcript, delta int) bool {
	if s.waiting {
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

func (t *transcriptView) Find(query string) {
	query = strings.TrimSpace(query)
	for _, id := range t.content.BlockIDs() {
		if t.entries[id].searchFolds(query != "") {
			t.projectEntry(id)
		}
	}
	t.search.begin(t.content, query)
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

type findDialog struct {
	dialog *base.Dialog
	field  *base.Text
}

type liveSearch struct {
	*findDialog
	transcript func() *transcriptView
	tasks      taskRunner
	notify     func(string)
}

func newLiveSearch(stack *workspaceScene, theme kit.Theme, glyphs kit.Glyphs, tasks taskRunner, transcript func() *transcriptView, notify func(string)) *liveSearch {
	p := &liveSearch{transcript: transcript, tasks: tasks, notify: notify}
	p.findDialog = newFindDialog(stack, theme, glyphs, "Search", "Find in the live transcript", nil, p.find)
	return p
}

func newFindDialog(stack *workspaceScene, theme kit.Theme, glyphs kit.Glyphs, title, label string, parent *base.Dialog, find func(string)) *findDialog {
	p := &findDialog{}
	field := base.NewText(base.TextConfig{Label: label, Placeholder: findPlaceholder, Check: requiredText})
	p.field = field
	form := kit.FormConfig{
		Behavior: base.FormConfig{
			Fields: []base.Field{field},
		},
		Scope:  theme.Scope(),
		Glyphs: glyphs,
		Hints:  []keymap.Action{base.Submit, base.Cancel},
	}
	form.Behavior.Keys = base.DefaultFormKeys()
	form.Behavior.Submit = func(base.SubmissionID) (scene.ActionState, error) {
		if !p.dialog.Open() || parent != nil && !parent.Open() {
			return scene.Unchanged, nil
		}
		p.dialog.Dismiss()
		find(field.Text())
		return scene.Applied, nil
	}

	dressed := kit.NewForm(form)
	p.dialog = stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   title,
			Content: dressed.Element(),
		},
		Scope:  theme.Scope(),
		Glyphs: glyphs,
		Where:  layout.Placement{Width: compactDialogWidth, Height: findDialogHeight},
	})
	return p
}

func (p *findDialog) show(query string) {
	p.field.Reset(query)
	if query != "" {
		p.field.Do(base.SelectAll)
	}
	p.dialog.Show()
}

func (p *liveSearch) find(query string) {
	p.transcript().Find(query)
	p.notify("searching for " + query)
}

func (p *liveSearch) clear() {
	p.transcript().Find("")
	p.notify("search cleared")
}

func (p *liveSearch) step(delta int) {
	view := p.transcript()
	if !view.search.step(view.content, delta) {
		p.notify("no active search matches")
		return
	}
	if !view.search.waiting {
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
	p.notify(label)
}

func (p *liveSearch) listen() {
	view := p.transcript()
	p.tasks.watchSearch(searchOperation, &view.search, func() *base.Transcript { return view.content }, func(update base.SearchUpdate, moved bool) {
		switch {
		case update.Err != nil:
			p.notify(fmt.Sprintf("search failed: %v", update.Err))
		case update.Initial || moved || view.search.waiting:
			p.reportMatches(view, update.Initial || moved)
		}
	})
}

func (r taskRunner) watchSearch(slot operationSlot, search *readingSearch, current func() *base.Transcript, updated func(base.SearchUpdate, bool)) {
	r.operations.Go(slot, func(ctx context.Context, lease *operationLease) {
		err := search.Watch(ctx, base.SearchWatch{
			Dispatch: r.dispatch.Dispatch, Changes: r.scene.Changes,
			Content: func() *base.Transcript {
				if !r.operations.Current(lease) {
					return nil
				}
				return current()
			},
			Updated: func(update base.SearchUpdate) {
				moved := update.Err == nil && search.steps != nil && search.Step(current(), *search.steps)
				updated(update, moved)
				search.waiting, search.steps = false, nil
			},
		})
		r.operations.failDelivery(err)
	})
}

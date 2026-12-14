package terminal

import (
	"context"
	"fmt"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const findPlaceholder = "text"

type transcriptSearch struct {
	worker   *readingSearch
	announce bool
	cursor   transcriptSearchCursor
}

type transcriptSearchCursor struct {
	point base.TextPoint
	index int
}

func newTranscriptSearch() transcriptSearch {
	return transcriptSearch{worker: newReadingSearch()}
}

func (s *transcriptSearch) Close() {
	if s.worker != nil {
		s.worker.Close()
	}
}

func (t *transcriptView) Find(query string) {
	t.search.worker.Find(t.content, query)
	t.search.announce = t.search.worker.query != ""
	t.search.cursor = transcriptSearchCursor{}
}

func (t *transcriptView) StepMatch(delta int) bool {
	index, ok := stepReadingMatch(t.content, delta)
	if ok {
		t.search.rememberCursor(t.content.Layout(), t.content.Matches()[index], index)
	}
	return ok
}

func (s *transcriptSearch) matchIndex(layout base.TranscriptLayout, matches []base.Match) int {
	if len(matches) == 0 {
		return 0
	}
	if at, valid := layout.Caret(s.cursor.point); valid {
		for index, match := range matches {
			if match.Row == at.Row && len(match.Spans) > 0 && match.Spans[0].Col == at.Col {
				return index
			}
		}
	}
	return min(s.cursor.index, len(matches)-1)
}

func (s *transcriptSearch) rememberCursor(layout base.TranscriptLayout, match base.Match, index int) {
	s.cursor = transcriptSearchCursor{index: index}
	if len(match.Spans) == 0 {
		return
	}
	if hit, ok := layout.Hit(base.Point{Row: match.Row, Col: match.Spans[0].Col}); ok {
		s.cursor.point = hit.Start
	}
}

type liveSearch struct {
	dialog     *presentationDialog
	field      *base.Text
	transcript func() *transcriptView
	tasks      taskRunner
	notify     func(string)
}

func newLiveSearch(stack *workspaceScene, theme kit.Theme, glyphs kit.Glyphs, tasks taskRunner, transcript func() *transcriptView, notify func(string)) *liveSearch {
	p := &liveSearch{transcript: transcript, tasks: tasks, notify: notify}
	field := base.NewText(base.TextConfig{Label: "Find in the live transcript", Placeholder: findPlaceholder, Initial: "", Check: requiredText})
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
		if !p.dialog.Open() {
			return scene.Unchanged, nil
		}
		p.dialog.Dismiss()
		p.find(field.Text())
		return scene.Applied, nil
	}

	dressed := kit.NewForm(form)
	p.dialog = newPresentationDialog(stack, kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   "Search",
			Content: formNavigation(dressed.Element(), func() { p.dialog.Dismiss() }),
		},
		Scope:  theme.Scope(),
		Glyphs: glyphs,
		Where:  layout.Placement{Width: compactDialogWidth, Height: findDialogHeight},
	})
	return p
}

func (p *liveSearch) show() {
	p.field.SetText("")
	p.dialog.Show()
}

func (p *liveSearch) find(query string) {
	p.transcript().Find(query)
	p.notify("searching for " + query)
}

func (p *liveSearch) step(delta int) {
	if !p.transcript().StepMatch(delta) {
		p.notify("no active search matches")
	}
}

func (p *liveSearch) listen() {
	view := p.transcript()
	p.tasks.operations.Go(searchOperation, func(ctx context.Context, lease *operationLease) {
		view.search.worker.listen(ctx, p.tasks, lease, func() *base.Transcript { return view.content }, func(result readingSearchResult) {
			accepted, err := view.search.worker.accept(view.content, result)
			if err != nil {
				p.notify(fmt.Sprintf("search failed: %v", err))
				return
			}
			if !accepted {
				return
			}
			search := &view.search
			if len(result.Matches) > 0 {
				layout := result.request.layout
				index := search.matchIndex(layout, result.Matches)
				search.rememberCursor(layout, result.Matches[index], index)
				if search.announce {
					view.content.RevealMatch(index)
				} else {
					view.content.SelectMatch(index)
				}
			}
			if search.announce {
				search.announce = false
				p.notify(fmt.Sprintf("%d match(es) for %q", len(result.Matches), result.Query))
			}
		})
	})
}

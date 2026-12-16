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

func matchCount(count int) string {
	if count == 1 {
		return "1 match"
	}
	return fmt.Sprintf("%d matches", count)
}

func (t *transcriptView) Find(query string) {
	query = strings.TrimSpace(query)
	if query != "" {
		// Search indexes displayed rows. Include the full prompt and reasoning,
		// while leaving tool output under the reader's control.
		for _, id := range t.content.BlockIDs() {
			entry := t.entries[id]
			switch entry.content.(type) {
			case *markdownBlock, *userMessageBlock:
				if entry.setDisclosure(disclosureExpanded) {
					t.projectEntry(id)
				}
			}
		}
	}
	t.search.Find(t.content, query)
}

type findDialog struct {
	dialog *base.Dialog
	field  *base.Text
}

type liveSearch struct {
	*findDialog
	transcript      func() *transcriptView
	tasks           taskRunner
	notify          func(string)
	awaitingResults bool
	pendingSteps    int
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

func (p *findDialog) show() {
	p.field.Reset("")
	p.dialog.Show()
}

func (p *liveSearch) find(query string) {
	p.transcript().Find(query)
	p.awaitingResults, p.pendingSteps = true, 0
	p.notify("searching for " + query)
}

func (p *liveSearch) step(delta int) {
	view := p.transcript()
	// A replacement transcript has the query immediately, but its first
	// scan may land after the user presses F3 against the previous frame.
	if p.awaitingResults && view.search.Query() != "" {
		p.pendingSteps += delta
		return
	}
	if !view.search.Step(view.content, delta) {
		p.notify("no active search matches")
		return
	}
	p.reportMatches(view)
}

func (p *liveSearch) reportMatches(view *transcriptView) {
	projection := view.content.Layout()
	total := view.content.MatchCount(projection)
	label := fmt.Sprintf("%s for %q", matchCount(total), view.search.Query())
	if index := view.content.CurrentMatch(projection); index >= 0 {
		label += fmt.Sprintf(" · match %d/%d", index+1, total)
	}
	p.notify(label)
}

func (p *liveSearch) listen() {
	view := p.transcript()
	p.awaitingResults = view.search.Query() != ""
	if !p.awaitingResults {
		p.pendingSteps = 0
	}
	p.tasks.watchSearch(searchOperation, &view.search, func() *base.Transcript { return view.content }, func(update base.SearchUpdate) {
		awaiting, steps := p.awaitingResults, p.pendingSteps
		p.awaitingResults, p.pendingSteps = false, 0
		switch {
		case update.Err != nil:
			p.notify(fmt.Sprintf("search failed: %v", update.Err))
		case steps != 0 && update.Count > 0:
			p.step(steps)
		case update.Initial || awaiting:
			p.reportMatches(view)
		}
	})
}

func (r taskRunner) watchSearch(slot operationSlot, search *base.TranscriptSearch, current func() *base.Transcript, updated func(base.SearchUpdate)) {
	r.operations.Go(slot, func(ctx context.Context, lease *operationLease) {
		err := search.Watch(ctx, base.SearchWatch{
			Dispatch: r.dispatch.Dispatch, Changes: r.scene.Changes,
			Content: func() *base.Transcript {
				if !r.operations.Current(lease) {
					return nil
				}
				return current()
			},
			Updated: updated,
		})
		r.operations.failDelivery(err)
	})
}

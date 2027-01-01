package terminal

import (
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

const (
	openReview      keymap.Action = "review request"
	readerSelect    keymap.Action = "select rows"
	previousHeading keymap.Action = "previous heading"
	nextHeading     keymap.Action = "next heading"
	backToList      keymap.Action = "back to list"
	stopShell       keymap.Action = "stop the shell"
	releaseShell    keymap.Action = "discard the log"
)

func readerKeys() *keymap.Map {
	keys := base.DefaultScrollKeys()
	for key, action := range map[rune]keymap.Action{
		'/': searchTranscript, 'n': nextMatch, 'N': previousMatch, 'x': clearSearch,
		'j': base.ScrollDown, 'k': base.ScrollUp, 'g': base.ScrollTop, 'G': base.ScrollBottom,
		'v': readerSelect, 'y': base.Copy, 'Y': copyMetadata, 'r': openSource,
		's': stopShell, 'd': releaseShell, 'b': backToList, '[': previousHeading, ']': nextHeading,
	} {
		keys.Bind(action, input.Chord{Rune: key})
	}
	keys.Bind(searchTranscript, input.Ctrl.Rune('f'))
	keys.Bind(openReview, input.Chord{Code: input.Tab})
	keys.SetPressOnly(openReview, true)
	keys.Bind(previousHeading, input.Shift.With(input.Left))
	keys.Bind(nextHeading, input.Shift.With(input.Right))
	keys.Bind(nextMatch, input.Chord{Code: input.F3})
	keys.Bind(previousMatch, input.Shift.With(input.F3))
	keys.Bind(base.Copy, input.Alt.Rune('c'))
	keys.Bind(copyMetadata, input.Alt.Rune('y'))
	keys.Bind(openSource, input.Alt.Rune('m'))
	keys.Bind(quoteSelection, input.Chord{Code: input.Enter})
	keys.Bind(quoteSelection, input.Alt.Rune('q'))
	keys.Bind(base.Close, input.Chord{Code: input.Esc})
	keys.Bind(base.Close, input.Chord{Rune: 'q'})
	for _, action := range []keymap.Action{searchTranscript, clearSearch, readerSelect, base.Copy, copyMetadata, openSource, quoteSelection, base.Close, stopShell, releaseShell, backToList} {
		keys.SetPressOnly(action, true)
	}
	return keys
}

func (r *readerPane) handleGesture(gesture base.TranscriptGesture) {
	if gesture.Kind != base.TranscriptClick {
		r.copy()
		return
	}
	if gesture.Changed {
		return
	}
	content := r.content.Layout()
	if top, _, ok := content.Extent(gesture.Block); ok {
		r.selection.SelectLine(content, base.Point{Row: top + gesture.Row})
	}
}

func (r *readerPane) clickControls(shown *scene.Snapshot[readerControls]) func(scene.Event) scene.EventResult {
	return func(event scene.Event) scene.EventResult {
		mouse, ok := event.Input().(input.Mouse)
		if !ok || !mouse.Presses(input.ButtonLeft) {
			return event.Result(false)
		}
		type readerTarget struct {
			footerTarget
			readerSelection
		}
		target, _ := event.Read(shown, func(row readerControls) readerTarget {
			target := readerTarget{footerTarget: row.at(mouse.Pos)}
			if target.action != "" && target.action != openReview {
				target.readerSelection = row.readerSelection
			}
			return target
		})
		switch {
		case target.action == "":
			return event.Result(false)
		case target.action == openReview:
			r.prompts.resumeReview(target.review)
		case target.readerSelection == r.selected() && target.current(r.search.Query()):
			r.do(target.action)
		}
		return event.Result(true)
	}
}

func (r *readerPane) do(action keymap.Action) bool {
	r.selection.Done()
	r.clearCopyNotice()
	if r.said.Read() {
		r.Tell("")
	}
	// The footer already asks for a new selection. Extending from two
	// intact endpoints must not accept changed text between them.
	switch action {
	case base.ScrollUp, base.ScrollDown, base.Copy, quoteSelection:
		if r.selection.Active() && r.selected().count == 0 {
			return true
		}
	}
	switch action {
	case openReview:
		if shown, ok := r.footer.Presented(r.group.Element()); ok {
			r.prompts.resumeReview(shown.review)
		}
	case base.Close:
		r.leave()
	case clearSearch:
		r.Find("")
	case searchTranscript:
		r.find.show()
	case nextMatch, previousMatch:
		if r.search.Query() == "" {
			r.find.show()
			return true
		}
		delta := 1
		if action == previousMatch {
			delta = -1
		}
		if r.search.Step(r.content, delta) {
			r.clearSelection()
		}
	case readerSelect:
		switch shown := r.selected(); {
		case !r.selection.Active():
			r.selectRow()
		case shown.hidden:
			r.scroll.Reveal(shown.first, shown.first+shown.count-1)
		default:
			r.clearSelection()
		}
	case base.ScrollUp, base.ScrollDown:
		if !r.selection.Active() {
			return false
		}
		if action == base.ScrollUp {
			r.extendSelection(-1)
		} else {
			r.extendSelection(1)
		}
	case base.ScrollBottom:
		if !r.live || r.selection.Active() {
			return false
		}
		r.scroll.ToBottom()
	case previousHeading:
		r.toPreviousHeading()
	case nextHeading:
		r.toNextHeading()
	case openSource:
		if r.toggleSource != nil && r.alternate != "" && !r.selection.Active() {
			r.toggleSource()
		}
	case backToList:
		if r.backToList != nil && !r.selection.Active() {
			r.backToList()
		}
	case stopShell, releaseShell:
		if !r.selection.Active() && r.shellAction == action {
			r.confirmShell(action)
		}
	case base.Copy:
		r.copy()
	case copyMetadata:
		r.copyValue(r.metadata)
	case quoteSelection:
		if r.quote != nil && r.selection.Active() {
			value, err := r.selection.Text(r.content.Layout())
			if err != nil {
				warnFailed(r, "quote the selection", err)
			} else if strings.TrimSpace(value) != "" {
				r.quote(value)
			}
		}
	default:
		return false
	}
	return true
}

func (r *readerPane) clearSelection() {
	r.selection.Clear()
	if resume := r.resume; resume != nil {
		r.resume = nil
		resume()
	}
}

func (r *readerPane) leave() {
	if r.selection.Active() || r.resume != nil {
		r.clearSelection()
		return
	}
	r.close()
}

func (r *readerPane) selectRow() {
	content := r.content.Layout()
	first := content.StartRow() + r.scroll.Offset()
	end := min(first+r.footer.Value().rows, content.EndRow())
	current := r.content.CurrentMatch(content)
	for index, rect := range r.content.MatchesIn(content, first, end) {
		if index == current && r.selection.SelectLine(content, base.Point{Row: rect.Min.Y}) {
			return
		}
	}
	for row := first; row < end; row++ {
		if r.selection.SelectLine(content, base.Point{Row: row}) {
			return
		}
	}
}

func (r *readerPane) extendSelection(delta int) {
	content := r.content.Layout()
	first, last := r.selection.Range()
	anchor, cursor := r.selection.Anchor(), last
	if anchor == last {
		cursor = first
	}
	at, ok := content.Caret(cursor)
	fixed, valid := content.Caret(anchor)
	if !ok || !valid {
		r.clearSelection()
		return
	}
	// A one-row selection can grow at either edge. Preserve the opposite
	// logical endpoint when crossing back over the anchor after a reflow.
	if at.Row == fixed.Row {
		anchor = first
		if delta < 0 {
			anchor = last
		}
	}
	for row := at.Row + delta; row >= content.StartRow() && row < content.EndRow(); row += delta {
		if !r.selection.SelectLine(content, base.Point{Row: row}) {
			continue
		}
		start, end := r.selection.Range()
		if anchor == last {
			end = start
		}
		r.selection.Set(content, base.TextRange{Start: anchor, End: end})
		r.scroll.Reveal(row-content.StartRow(), row-content.StartRow())
		return
	}
}

package terminal

import (
	"fmt"
	"slices"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

type turnChoice struct {
	id     base.BlockID
	origin entryOrigin
	source string
}

func (t *transcriptView) userTurn(id base.BlockID) (*userMessageBlock, bool) {
	entry := t.entries[id]
	if entry == nil {
		return nil, false
	}
	block, ok := entry.content.(*userMessageBlock)
	return block, ok && t.history.root(entry.origin.run)
}

func (t *transcriptView) pinnedTurn() turnChoice {
	if !t.scroll.FollowingEnd() {
		first, _ := t.content.Visible()
		for i := t.content.BlockIndex(first); i >= 0; i-- {
			id := t.content.ItemAt(i).ID()
			if user, ok := t.userTurn(id); ok {
				top, _, found := t.content.Layout().Extent(id)
				if found && top < t.content.Layout().StartRow()+t.scroll.Offset() {
					return turnChoice{id: id, origin: t.entries[id].origin, source: user.source}
				}
				break
			}
		}
	}
	return turnChoice{}
}

func (t *transcriptView) turns() []turnChoice {
	var turns []turnChoice
	for i := range t.content.Len() {
		id := t.content.ItemAt(i).ID()
		if user, ok := t.userTurn(id); ok {
			turns = append(turns, turnChoice{id: id, origin: t.entries[id].origin, source: user.source})
		}
	}
	return turns
}

func (a *app) newTurnPicker() *pickerDialog[turnChoice] {
	return newPickerDialog(pickerDialogConfig[turnChoice]{
		stack: &a.stack, theme: a.prompt.theme, glyphs: a.transcript.glyphs,
		title: "Jump to turn", search: "search recent prompts",
		where:  layout.Placement{Width: wideDialogWidth, Height: standardDialogHeight},
		label:  func(turn turnChoice) string { return statusLineText(turn.source) },
		detail: func(turn turnChoice) string { return shortIdentity(turn.origin.run) },
		preview: func(turn turnChoice, width int) []text.Line {
			return a.transcript.previewTurn(turn.origin, width)
		},
		choose: func(turn turnChoice) { a.goToTurn(turn.origin) },
	})
}

func (t *transcriptView) previewTurn(origin entryOrigin, width int) []text.Line {
	var prompt *userMessageBlock
	var reply string
	calls := 0
	for i := range t.content.Len() {
		id := t.content.ItemAt(i).ID()
		entry := t.entries[id]
		if user, ok := t.userTurn(id); ok {
			if prompt != nil {
				break
			}
			if entry.origin == origin {
				prompt = user
			}
			continue
		}
		if prompt == nil || entry.origin.run != origin.run {
			continue
		}
		switch block := entry.content.(type) {
		case *markdownBlock:
			if block.details == disclosureFixed {
				reply = block.source
			}
		case *toolBlock:
			calls += len(block.rows)
		}
	}
	if prompt == nil {
		return []text.Line{text.Of("Turn no longer in the live transcript", t.theme.Warning)}
	}
	promptLine := append(text.Of("You    ", t.theme.Accent), text.Of(statusLineText(prompt.source), t.theme.Strong)...)
	lines := promptLine.Preview(width, 2, t.glyphs.Ellipsis)
	if reply != "" {
		lines = append(lines, append(text.Of("Flame  ", t.theme.Info), text.Of(statusLineText(reply), t.theme.Text)...))
	}
	if calls > 0 {
		lines = append(lines, text.Of(countedNoun(calls, "tool call"), t.theme.Muted))
	}
	return lines
}

func (a *app) showTurns() {
	choices := a.transcript.turns()
	if len(choices) == 0 {
		a.message("no user turns in the live transcript · " + firstKey(a.keys.application, showTimeline) + " for saved runs")
		return
	}
	slices.Reverse(choices)
	a.turnPicker.show(choices)
}

func (a *app) goToTurn(origin entryOrigin) {
	// Local block IDs can be reused after a refresh. Resolve the displayed
	// Runtime identity in the current projection before moving the reader.
	t := a.transcript
	for _, turn := range t.turns() {
		if turn.origin == origin {
			if err := a.shell.FocusTranscript(); err != nil {
				a.message("could not focus the transcript: " + err.Error())
				return
			}
			t.alignTurn(turn.id)
			return
		}
	}
	a.message("turn left the live transcript · " + firstKey(a.keys.application, showTimeline) + " for saved runs")
}

func (t *transcriptView) alignTurn(id base.BlockID) {
	t.content.SetCurrent(id)
	t.selection.Clear()
	t.content.RestoreReading(base.ReadingAnchor{}, id)
}

func (a *app) toggleSidebar() {
	a.shell.hideSidebar = !a.shell.hideSidebar
	a.shell.Element().Invalidate()
	if a.shell.hideSidebar {
		a.message("turn sidebar hidden")
	} else {
		a.message(fmt.Sprintf("turn sidebar enabled from %d columns", sidebarMinWidth))
	}
}

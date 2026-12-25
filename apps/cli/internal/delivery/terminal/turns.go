package terminal

import (
	"fmt"
	"image"
	"slices"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	turnPreviewRows = 8
	// The marker and an age take this much of a turn's row.
	turnDetailWidth = 8
)

type turnChoice struct {
	id     base.BlockID
	origin entryOrigin
	source string
	at     time.Time
}

func (t *transcriptView) userTurn(id base.BlockID) (*userMessageBlock, bool) {
	entry := t.entries[id]
	if entry == nil {
		return nil, false
	}
	block, ok := entry.content.(*userMessageBlock)
	return block, ok && t.history.root(entry.origin.run)
}

func (t *transcriptView) pinnedTurn(window base.TranscriptView) turnChoice {
	first, row, ok := window.Content.At(window.BodyFrom)
	if !ok {
		return turnChoice{}
	}
	for i := t.content.BlockIndex(first); i >= 0; i-- {
		id := t.content.ItemAt(i).ID()
		if user, ok := t.userTurn(id); ok {
			if id != first || row > t.entries[id].lead.rows()+user.margin {
				return turnChoice{id: id, origin: t.entries[id].origin, source: user.source, at: user.at}
			}
			break
		}
	}
	return turnChoice{}
}

// turns lists the recorded prompts. An echoed prompt has no identity yet that
// would still lead to it after the next snapshot.
func (t *transcriptView) turns() []turnChoice {
	var turns []turnChoice
	for i := range t.content.Len() {
		id := t.content.ItemAt(i).ID()
		if user, ok := t.userTurn(id); ok && t.entries[id].origin.block != "" {
			turns = append(turns, turnChoice{id: id, origin: t.entries[id].origin, source: user.source, at: user.at})
		}
	}
	return turns
}

func (a *app) newTurnPicker() *pickerDialog[turnChoice] {
	return newPickerDialog(pickerDialogConfig[turnChoice]{
		stack: a.stack, title: "Jump to turn", verb: always[turnChoice]("jump"),
		pickerConfig: pickerConfig[turnChoice]{
			placeholder: "search recent prompts",
			label:       func(turn turnChoice) string { return statusLineText(turn.source) },
			detail:      func(turn turnChoice) string { return compactRelativeAge(turn.at) },
			preview: func(turn turnChoice, width int) kit.Stack {
				return a.transcript.previewTurn(turn, width)
			},
			previewRows: turnPreviewRows,
			choose:      func(turn turnChoice) { a.goToTurn(turn.origin) },
		},
	})
}

// previewTurn shows how the turn was answered. The row above it holds the
// prompt unless that is too long for one line.
func (t *transcriptView) previewTurn(turn turnChoice, width int) kit.Stack {
	var found bool
	var last grid.Drawable
	for i := range t.content.Len() {
		id := t.content.ItemAt(i).ID()
		entry := t.entries[id]
		if _, ok := t.userTurn(id); ok {
			if found {
				break
			}
			found = entry.origin == turn.origin
			continue
		}
		if !found || entry.origin.run != turn.origin.run {
			continue
		}
		if message, ok := entry.content.(*markdownBlock); ok && message.assistant {
			last = message.insetBody()
		} else if _, reply := last.(kit.Indent); !reply {
			last = entry.content
		}
	}
	if !found {
		return previewLines([]text.Line{text.Of("Turn no longer in the live transcript", t.theme.Warning)}, t.theme.Glyphs)
	}
	var preview kit.Stack
	if text.Width(statusLineText(turn.source)) > width-turnDetailWidth {
		preview = append(preview, newPromptExcerpt(t.theme, turn.source))
	}
	if last != nil {
		preview = append(preview, last)
	}
	return preview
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
	if a.shell.sidebar == sidebarShown || a.shell.sidebar.visible(image.Pt(a.loop.Size())) {
		a.shell.sidebar = sidebarHidden
		a.flashPrompt("turn sidebar hidden")
	} else {
		a.shell.sidebar = sidebarShown
		a.flashPrompt(fmt.Sprintf("turn sidebar enabled from %d columns", sidebarMinWidth))
	}
	a.shell.Invalidate()
}

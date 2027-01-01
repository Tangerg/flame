package terminal

import (
	"fmt"
	"image"
	"slices"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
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
	prompt string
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

// ownPrompt reports a prompt that the user wrote. One without a block is still
// an echo of what was sent.
func (t *transcriptView) ownPrompt(id base.BlockID) bool {
	block, ok := t.userTurn(id)
	return ok && block.speaker == selfSpeaker
}

func (t *transcriptView) lastPrompt() base.BlockID {
	for i := t.content.Len() - 1; i >= 0; i-- {
		if id := t.content.ItemAt(i).ID(); t.ownPrompt(id) {
			return id
		}
	}
	return 0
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
				return turnChoice{id: id, origin: t.entries[id].origin, prompt: user.name, at: user.at}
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
			turns = append(turns, turnChoice{id: id, origin: t.entries[id].origin, prompt: user.name, at: user.at})
		}
	}
	return turns
}

func (a *app) newTurnPicker() *control.PickerDialog[turnChoice] {
	return control.NewPickerDialog(control.PickerDialogConfig[turnChoice]{
		Stack: a.stack, Title: "Jump to turn", Verb: control.Always[turnChoice]("jump"),
		PickerConfig: control.PickerConfig[turnChoice]{
			Placeholder: "search recent prompts",
			Label:       func(turn turnChoice) string { return reading.OneLine(turn.prompt) },
			Detail:      func(turn turnChoice) string { return compactRelativeAge(turn.at) },
			Preview: func(turn turnChoice, width int) kit.Stack {
				return a.transcript.previewTurn(turn, width)
			},
			PreviewRows: turnPreviewRows,
			Choose:      func(turn turnChoice) { a.goToTurn(turn.origin) },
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
		if message, ok := entry.content.(*markdownBlock); ok {
			last = message.insetBody(width)
		} else if _, reply := last.(kit.Indent); !reply {
			last = entry.content
		}
	}
	if !found {
		return control.PreviewLines([]text.Line{text.Of("No longer in the conversation on screen", t.Theme.Warning)}, t.Theme.Glyphs)
	}
	var preview kit.Stack
	if text.Width(reading.OneLine(turn.prompt)) > width-turnDetailWidth {
		preview = append(preview, newPromptExcerpt(t.Theme, turn.prompt))
	}
	if last != nil {
		preview = append(preview, last)
	}
	return preview
}

func (a *app) showTurns() {
	choices := a.transcript.turns()
	if len(choices) == 0 {
		a.status.Tell("there are no prompts on this page · " + control.FirstKey(a.keys.application, showTimeline) + " for saved runs")
		return
	}
	slices.Reverse(choices)
	a.turnPicker.Show(choices)
}

func (a *app) goToTurn(origin entryOrigin) {
	// Local block IDs can be reused after a refresh. Resolve the displayed
	// Runtime identity in the current projection before moving the reader.
	t := a.transcript
	for _, turn := range t.turns() {
		if turn.origin == origin {
			if err := a.shell.FocusTranscript(); err != nil {
				warnFailed(a.status, "focus the conversation", err)
				return
			}
			t.alignTurn(turn.id)
			return
		}
	}
	a.status.Tell("that prompt has left this page · " + control.FirstKey(a.keys.application, showTimeline) + " for saved runs")
}

func (t *transcriptView) alignTurn(id base.BlockID) {
	t.content.SetCurrent(id)
	t.selection.Clear()
	t.page.Show(id)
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

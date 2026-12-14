package terminal

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	shortcutAreaMinWidth = 4
	shortcutAreaMaxWidth = 12
	shortcutKeysMinWidth = 8
	shortcutKeysMaxWidth = 28
)

type shortcutRow struct {
	area        string
	bindings    string
	description string
}

type shortcutDefinition struct {
	area        string
	action      keymap.Action
	description string
	keys        *keymap.Map
}

func showShortcutGuide(stack *workspaceScene, theme kit.Theme, glyphs kit.Glyphs, applicationKeys, transcriptKeys *keymap.Map) {
	guideKeys := base.DefaultScrollKeys()
	for _, binding := range base.DefaultDialogKeys().Keys(base.Close) {
		guideKeys.Bind(base.Close, binding...)
	}
	rows := collectShortcutRows(applicationKeys, transcriptKeys, guideKeys)
	table := &kit.Table{
		Theme: theme,
		Columns: []kit.Column{
			{Title: "Area", Size: layout.Measured(shortcutAreaMinWidth, shortcutAreaMaxWidth)},
			{Title: "Keys", Size: layout.Measured(shortcutKeysMinWidth, shortcutKeysMaxWidth)},
			{Title: "Action", Size: layout.Flex(1)},
		},
		Rows:   len(rows),
		Header: true,
		Gap:    2,
		Cell: func(row, column int) kit.Cell {
			entry := rows[row]
			values := [...]string{entry.area, entry.bindings, entry.description}
			styles := [...]grid.Style{theme.Subtle, theme.Accent, theme.Text}
			return kit.LabelCell(kit.Label{Text: values[column], Style: styles[column], Ellipsis: glyphs.Ellipsis})
		},
	}
	viewport := base.NewViewport(base.ViewportConfig{Content: scene.NewElement(scene.Passive(table))})
	viewport.SetKeys(guideKeys)
	stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   "Shortcuts",
			Content: viewport.Element(),
			Keys:    guideKeys,
		},
		Scope:  theme.Scope(),
		Glyphs: glyphs,
		Where:  layout.Placement{Width: standardDialogWidth, Height: tallDialogHeight},
	}).Show()
}

const shortcutAreaGuide = "Guide"

func collectShortcutRows(applicationKeys, transcriptKeys, guideKeys *keymap.Map) []shortcutRow {
	definitions := []shortcutDefinition{
		{area: shortcutAreaGuide, action: base.ScrollUp, description: "scroll this guide up", keys: guideKeys},
		{area: shortcutAreaGuide, action: base.ScrollDown, description: "scroll this guide down", keys: guideKeys},
		{area: shortcutAreaGuide, action: base.Close, description: "close this guide", keys: guideKeys},
		{area: commandCategoryComposer, action: sendPrompt, description: "send prompt or queue follow-up", keys: applicationKeys},
		{area: commandCategoryComposer, action: insertNewline, description: "insert a newline", keys: applicationKeys},
		{area: commandCategoryComposer, action: toggleMultiline, description: "swap send and newline in the main composer", keys: applicationKeys},
		{area: commandCategoryComposer, action: steerPrompt, description: "steer the current run with this draft", keys: applicationKeys},
		{area: commandCategoryComposer, action: cancelRun, description: "clear draft or cancel active run", keys: applicationKeys},
		{area: commandCategoryComposer, action: historyPrevious, description: "recall previous prompt", keys: applicationKeys},
		{area: commandCategoryComposer, action: historyNext, description: "recall next prompt", keys: applicationKeys},
		{area: commandCategoryComposer, action: promptHistory, description: "search prompts from an empty draft", keys: applicationKeys},
		{area: commandCategoryComposer, action: stashPrompt, description: "stash draft or restore newest stash", keys: applicationKeys},
		{area: commandCategoryComposer, action: editPrompt, description: "edit prompt in external editor", keys: applicationKeys},
		{area: commandCategoryComposer, action: voiceInput, description: "dictate into draft, Esc to discard", keys: applicationKeys},
		{area: commandCategoryComposer, action: chooseModel, description: "choose provider and model", keys: applicationKeys},
		{area: commandCategoryApplication, action: commandPalette, description: "open command palette", keys: applicationKeys},
		{area: commandCategoryApplication, action: showShortcuts, description: "open this shortcut guide", keys: applicationKeys},
		{area: commandCategoryApplication, action: showSessions, description: "search and switch sessions", keys: applicationKeys},
		{area: commandCategoryApplication, action: showDashboard, description: "monitor agents across sessions", keys: applicationKeys},
		{area: commandCategoryApplication, action: newSession, description: "press twice for a new session", keys: applicationKeys},
		{area: commandCategoryApplication, action: jumpTurn, description: "find a user turn in the live transcript", keys: applicationKeys},
		{area: commandCategoryApplication, action: showTimeline, description: "inspect runs and live subagents", keys: applicationKeys},
		{area: commandCategoryApplication, action: searchTranscript, description: "find text in the live transcript", keys: applicationKeys},
		{area: commandCategoryApplication, action: manageQueue, description: "manage queued follow-ups", keys: applicationKeys},
		{area: commandCategoryApplication, action: toggleDetails, description: "expand or collapse all tool details", keys: applicationKeys},
		{area: commandCategoryApplication, action: nextMatch, description: "go to next search match", keys: applicationKeys},
		{area: commandCategoryApplication, action: previousMatch, description: "go to previous search match", keys: applicationKeys},
		{area: commandCategoryApplication, action: quitApp, description: "quit after confirmation", keys: applicationKeys},
		{area: commandCategoryTranscript, action: commandPalette, description: "open command palette", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: scrollPageUp, description: "scroll one page up", keys: applicationKeys},
		{area: commandCategoryTranscript, action: scrollPageDown, description: "scroll one page down", keys: applicationKeys},
		{area: commandCategoryTranscript, action: scrollTop, description: "jump to the beginning", keys: applicationKeys},
		{area: commandCategoryTranscript, action: scrollBottom, description: "jump to the latest output", keys: applicationKeys},
		{area: commandCategoryTranscript, action: previousTurn, description: "previous user turn", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: nextTurn, description: "next user turn", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: previousTurnTop, description: "previous turn at top of window", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: nextTurnTop, description: "next turn at top of window", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: halfPageUp, description: "scroll half a page up", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: halfPageDown, description: "scroll half a page down", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: base.ScrollUp, description: "scroll one line up", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: base.ScrollDown, description: "scroll one line down", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: base.SelectPrev, description: "select previous entry", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: base.SelectNext, description: "select next entry", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: base.SelectFirst, description: "select first retained entry", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: base.SelectLast, description: "select last retained entry", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: base.Expand, description: "expand tool or reasoning", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: base.Collapse, description: "collapse tool or reasoning", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: toggleDetails, description: "toggle details or read message", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: toggleReasoning, description: "expand or collapse all reasoning", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: toggleFolds, description: "toggle all tools and reasoning", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: searchTranscript, description: "find text in transcript", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: nextMatch, description: "next search match", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: previousMatch, description: "previous search match", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: openReader, description: "read full entry", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: openSource, description: "read reply or reasoning as Markdown", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: base.Copy, description: "copy selected entry", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: copyMetadata, description: "copy command, path or entry IDs", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: transcriptPrompt, description: "return to draft or pending decision", keys: transcriptKeys},
	}

	rows := make([]shortcutRow, 0, len(definitions))
	for _, definition := range definitions {
		bindings := formatKeyBindings(definition.keys, definition.action, " / ")
		if bindings == "" {
			continue
		}
		rows = append(rows, shortcutRow{
			area: definition.area, bindings: bindings, description: definition.description,
		})
	}
	return rows
}

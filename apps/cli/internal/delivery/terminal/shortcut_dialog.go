package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
)

type shortcutRow struct {
	area        string
	key         string
	description string
}

type shortcutDefinition struct {
	area        string
	action      keymap.Action
	description string
	keys        *keymap.Map
}

func (a *app) ShowShortcuts() {
	guideKeys := base.DefaultListKeys()
	for _, binding := range base.DefaultDialogKeys().Keys(base.Close) {
		guideKeys.Bind(base.Close, binding...)
	}
	guide := newPickerDialog(pickerDialogConfig[shortcutRow]{
		stack: &a.stack, theme: a.prompt.theme, glyphs: a.transcript.glyphs,
		title: "Shortcuts", search: "search keys or actions",
		where:  layout.Placement{Width: standardDialogWidth, Height: tallDialogHeight},
		label:  func(row shortcutRow) string { return row.key },
		detail: func(row shortcutRow) string { return row.description + format.Separator + row.area },
		choose: func(row shortcutRow) {
			a.flashPrompt(row.key + " · " + row.description)
		},
	})
	guide.picker.hint = "· enter show hint · esc close"
	guide.picker.renderer = columnRows{
		DefaultCompletionRenderer: base.DefaultCompletionRenderer{Marker: a.transcript.glyphs.Marker}, column: shortcutDetailColumn,
	}
	a.inputDialog = guide.dialog
	guide.show(a.shortcutRows(guideKeys))
}

const (
	shortcutAreaGuide    = "Guide"
	shortcutDetailColumn = 20
)

func (a *app) shortcutRows(guideKeys *keymap.Map) []shortcutRow {
	keys := a.keys.keyBindings
	transcriptKeys, readerKeys, shellKeys := a.transcript.keys, a.reader.pane.keys, &a.shellPicker.keys
	applicationKeys := keys.application
	definitions := []shortcutDefinition{
		{area: shortcutAreaGuide, action: base.SelectPrev, description: "previous shortcut", keys: guideKeys},
		{area: shortcutAreaGuide, action: base.SelectNext, description: "next shortcut", keys: guideKeys},
		{area: shortcutAreaGuide, action: base.Close, description: "close this guide", keys: guideKeys},
		{area: commandCategoryComposer, action: sendPrompt, description: "send prompt or queue follow-up", keys: applicationKeys},
		{area: commandCategoryComposer, action: insertNewline, description: "insert a newline", keys: applicationKeys},
		{area: commandCategoryComposer, action: base.SelectAll, description: "select the entire draft", keys: keys.editor},
		{area: commandCategoryComposer, action: base.ExtendWordLeft, description: "select word to left", keys: keys.editor},
		{area: commandCategoryComposer, action: base.ExtendWordRight, description: "select word to right", keys: keys.editor},
		{area: commandCategoryComposer, action: base.Copy, description: "copy selected text", keys: keys.editor},
		{area: commandCategoryComposer, action: base.Cut, description: "cut selected text", keys: keys.editor},
		{area: commandCategoryComposer, action: base.Paste, description: "paste clipboard text", keys: keys.editor},
		{area: commandCategoryComposer, action: base.Undo, description: "undo an edit", keys: keys.editor},
		{area: commandCategoryComposer, action: base.Redo, description: "redo an edit", keys: keys.editor},
		{area: commandCategoryComposer, action: toggleMultiline, description: "toggle multiline input", keys: applicationKeys},
		{area: commandCategoryComposer, action: steerPrompt, description: "steer the current run with this draft", keys: applicationKeys},
		{area: commandCategoryComposer, action: cancelRun, description: "clear draft or cancel active run", keys: applicationKeys},
		{area: commandCategoryComposer, action: historyPrevious, description: "recall previous prompt", keys: applicationKeys},
		{area: commandCategoryComposer, action: historyNext, description: "recall next prompt", keys: applicationKeys},
		{area: commandCategoryComposer, action: promptHistory, description: "search prompt history", keys: applicationKeys},
		{area: commandCategoryComposer, action: attachFile, description: "attach a local file", keys: applicationKeys},
		{area: commandCategoryComposer, action: manageAttachments, description: "inspect or remove attachments", keys: applicationKeys},
		{area: commandCategoryComposer, action: stashPrompt, description: "stash draft or restore newest stash", keys: applicationKeys},
		{area: commandCategoryComposer, action: editPrompt, description: "edit prompt in external editor", keys: applicationKeys},
		{area: commandCategoryComposer, action: voiceInput, description: "voice input, Esc to discard", keys: applicationKeys},
		{area: commandCategoryRuntime, action: approvalMode, description: "change Runtime approvals or switch session Plan mode", keys: applicationKeys},
		{area: "Tool approval", action: alwaysApprove, description: "switch the Runtime default to YOLO or back to Safe", keys: keys.approval},
		{area: commandCategoryComposer, action: chooseModel, description: "choose provider and model", keys: applicationKeys},
		{area: commandCategoryApplication, action: commandPalette, description: "open command palette", keys: applicationKeys},
		{area: commandCategoryApplication, action: showShortcuts, description: "show shortcut keys", keys: applicationKeys},
		{area: commandCategoryApplication, action: showSessions, description: "search and switch sessions", keys: applicationKeys},
		{area: commandCategoryApplication, action: showDashboard, description: "monitor agents across sessions", keys: applicationKeys},
		{area: commandCategoryApplication, action: newSession, description: "press twice for a new session", keys: applicationKeys},
		{area: commandCategoryApplication, action: toggleSidebar, description: "toggle the sidebar on wide terminals", keys: applicationKeys},
		{area: commandCategoryApplication, action: showPlan, description: "read the complete session plan", keys: applicationKeys},
		{area: commandCategoryApplication, action: showLiveOutput, description: "follow active output or browse session shells", keys: applicationKeys},
		{area: commandCategoryApplication, action: jumpTurn, description: "find a user turn in the live transcript", keys: applicationKeys},
		{area: commandCategoryApplication, action: showTimeline, description: "open the run timeline", keys: applicationKeys},
		{area: commandCategoryApplication, action: searchTranscript, description: "find text in the live transcript", keys: applicationKeys},
		{area: commandCategoryApplication, action: manageQueue, description: "manage queued follow-ups", keys: applicationKeys},
		{area: commandCategoryApplication, action: toggleDetails, description: "expand or collapse all tool details", keys: applicationKeys},
		{area: commandCategoryApplication, action: nextMatch, description: "go to next search match", keys: applicationKeys},
		{area: commandCategoryApplication, action: previousMatch, description: "go to previous search match", keys: applicationKeys},
		{area: commandCategoryApplication, action: quitApp, description: "quit after confirmation", keys: applicationKeys},
		{area: commandCategoryTranscript, action: transcriptPrompt, description: "return to draft or pending decision", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: openReader, description: "read full entry", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: openSource, description: "read Markdown source", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: base.Copy, description: "copy selection or entry", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: quoteSelection, description: "quote selection or entry in the draft", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: reusePrompt, description: "insert a previous prompt as text without its files", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: copyMetadata, description: "copy command, path or entry IDs", keys: transcriptKeys},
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
		{area: commandCategoryTranscript, action: base.Expand, description: "expand selected entry", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: base.Collapse, description: "collapse selected entry", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: toggleDetails, description: "toggle details or read message", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: toggleReasoning, description: "expand or collapse all reasoning", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: toggleFolds, description: "expand or collapse all entries", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: searchTranscript, description: "find text in transcript", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: nextMatch, description: "next search match", keys: transcriptKeys},
		{area: commandCategoryTranscript, action: previousMatch, description: "previous search match", keys: transcriptKeys},
		{area: shellPickerTitle, action: toggleRunningShells, description: "toggle running shells only", keys: shellKeys},
		{area: shellPickerTitle, action: stopShell, description: "review stopping the selected shell", keys: shellKeys},
		{area: shellPickerTitle, action: releaseShell, description: "review releasing the selected log", keys: shellKeys},
		{area: "Reader", action: readerSelect, description: "select the current match row or first visible line", keys: readerKeys},
		{area: "Reader", action: base.ScrollUp, description: "scroll up or extend the selection", keys: readerKeys},
		{area: "Reader", action: base.ScrollDown, description: "scroll down or extend the selection", keys: readerKeys},
		{area: "Reader", action: openSource, description: "switch text and Markdown or shell output and details", keys: readerKeys},
		{area: "Reader", action: backToShells, description: "return to the filtered shell list", keys: readerKeys},
		{area: "Reader", action: stopShell, description: "review stopping this shell", keys: readerKeys},
		{area: "Reader", action: releaseShell, description: "review releasing this shell log", keys: readerKeys},
		{area: "Reader", action: base.ScrollBottom, description: "follow the latest output", keys: readerKeys},
		{area: "Reader", action: quoteSelection, description: "quote selected transcript text in the draft", keys: readerKeys},
		{area: "Reader", action: base.Copy, description: "copy selected text or full content", keys: readerKeys},
		{area: "Reader", action: copyMetadata, description: "copy command, path or entry IDs", keys: readerKeys},
		{area: "Reader", action: searchTranscript, description: "find in the full reader", keys: readerKeys},
		{area: "Reader", action: nextMatch, description: "next reader match", keys: readerKeys},
		{area: "Reader", action: previousMatch, description: "previous reader match", keys: readerKeys},
		{area: "Reader", action: clearSearch, description: "clear the reader search", keys: readerKeys},
		{area: "Reader", action: base.Close, description: "clear selection or close reader", keys: readerKeys},
	}

	current := commandCategoryComposer
	if a.shell.TranscriptFocused() {
		current = commandCategoryTranscript
	}
	var first, rest []shortcutRow
	for _, definition := range definitions {
		var earlier *keymap.Map
		switch definition.keys {
		case transcriptKeys:
			earlier = keys.reading
		case keys.editor:
			earlier = applicationKeys
		case readerKeys, shellKeys:
			earlier = keys.global
		}
		bindings := definition.keys.KeysAfter(definition.action, earlier)
		if len(bindings) == 0 {
			continue
		}
		row := shortcutRow{area: definition.area, key: bindings[0].String(), description: definition.description}
		// Keep alternate bindings searchable without pushing the action off screen.
		if len(bindings) > 1 {
			row.description += " · " + formatKeySequences(bindings[1:], " / ")
		}
		if row.area == current {
			first = append(first, row)
		} else {
			rest = append(rest, row)
		}
	}
	return append(first, rest...)
}

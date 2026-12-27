package terminal

import (
	"cmp"
	"image"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
)

// shortcutRow is a shortcut, or the area of those below if it has no key.
type shortcutRow struct {
	area, key, description string
	// others are more keys for the same action.
	others string
}

// shortcutDefinition needs no description if a command does the same.
type shortcutDefinition struct {
	area        string
	action      keymap.Action
	description string
	keys        *keymap.Map
}

func (a *app) ShowShortcuts() {
	var guide *pickerDialog[shortcutRow]
	guide = newPickerDialog(pickerDialogConfig[shortcutRow]{
		stack: a.stack, title: "Shortcuts", verb: always[shortcutRow]("show hint"),
		pickerConfig: pickerConfig[shortcutRow]{
			placeholder: "search keys or actions", column: shortcutDetailColumn, followSelection: true,
			label: func(row shortcutRow) string { return row.key },
			detail: func(row shortcutRow) string {
				if guide.picker.Query().Empty() {
					return row.description
				}
				return row.description + format.Separator + row.area
			},
			aside:   func(row shortcutRow) text.Line { return text.Line{{Text: row.others}} },
			heading: func(row shortcutRow) (string, bool) { return row.area, row.key == "" },
			choose: func(row shortcutRow) {
				keys := row.key
				if row.others != "" {
					keys += " / " + row.others
				}
				a.showShortcutHint(keys + format.Separator + row.description)
			},
		},
	})
	a.inputDialog = guide.dialog
	guide.show(a.shortcutRows())
}

func (a *app) showShortcutHint(label string) {
	space := image.Pt(a.loop.Size())
	width := a.shell.bounds(space).Dx() - a.prompt.box.Overhead().X
	if densityForShell(space.X, space.Y).usesMinimalPrompt() || text.Width(label)+2 > width {
		a.status.tell(label)
		return
	}
	a.flashPrompt(label)
}

const shortcutDetailColumn = 18

func (a *app) shortcutRows() []shortcutRow {
	const anywhere = "Anywhere"
	keys := a.keys.keyBindings
	transcriptKeys, readerKeys, shellKeys := a.transcript.keys, a.reader.pane.keys, &a.shellPicker.keys
	modelKeys, providerKeys := &a.screens.options.keys, &a.screens.modelConfig.keys
	applicationKeys := keys.application
	definitions := []shortcutDefinition{
		{area: commandCategoryComposer, action: sendPrompt, description: "Send, or queue a follow-up during a run", keys: applicationKeys},
		{area: commandCategoryComposer, action: insertNewline, description: "Insert a newline", keys: applicationKeys},
		{area: commandCategoryComposer, action: toggleMultiline, keys: applicationKeys},
		{area: commandCategoryComposer, action: steerPrompt, keys: applicationKeys},
		{area: commandCategoryComposer, action: cancelRun, description: "Clear the draft or stop the run", keys: applicationKeys},
		{area: commandCategoryComposer, action: historyPrevious, description: "Recall the previous prompt", keys: applicationKeys},
		{area: commandCategoryComposer, action: historyNext, description: "Recall the next prompt", keys: applicationKeys},
		{area: commandCategoryComposer, action: promptHistory, keys: applicationKeys},
		{area: commandCategoryComposer, action: attachFile, keys: applicationKeys},
		{area: commandCategoryComposer, action: manageAttachments, keys: applicationKeys},
		{area: commandCategoryComposer, action: stashPrompt, description: "Put the draft aside or take the newest back", keys: applicationKeys},
		{area: commandCategoryComposer, action: editPrompt, keys: applicationKeys},
		{area: commandCategoryComposer, action: voiceInput, keys: applicationKeys},
		{area: commandCategoryComposer, action: approvalMode, keys: applicationKeys},
		{area: commandCategoryComposer, action: chooseModel, keys: applicationKeys},
		{area: commandCategoryComposer, action: base.Undo, description: "Undo an edit", keys: keys.editor},
		{area: commandCategoryComposer, action: base.Redo, description: "Redo an edit", keys: keys.editor},
		{area: commandCategoryComposer, action: base.SelectAll, description: "Select the whole draft", keys: keys.editor},
		{area: commandCategoryComposer, action: base.ExtendWordLeft, description: "Select the word to the left", keys: keys.editor},
		{area: commandCategoryComposer, action: base.ExtendWordRight, description: "Select the word to the right", keys: keys.editor},
		{area: commandCategoryComposer, action: base.Copy, description: "Copy the selected text", keys: keys.editor},
		{area: commandCategoryComposer, action: base.Cut, description: "Cut the selected text", keys: keys.editor},
		{area: commandCategoryComposer, action: base.Paste, description: "Paste text", keys: keys.editor},
		{area: anywhere, action: commandPalette, keys: applicationKeys},
		{area: anywhere, action: showShortcuts, keys: applicationKeys},
		{area: anywhere, action: showSessions, keys: applicationKeys},
		{area: anywhere, action: showDashboard, keys: applicationKeys},
		{area: anywhere, action: newSession, description: "Start a new session, press twice", keys: applicationKeys},
		{area: anywhere, action: jumpTurn, keys: applicationKeys},
		{area: anywhere, action: searchTranscript, keys: applicationKeys},
		{area: anywhere, action: nextMatch, keys: applicationKeys},
		{area: anywhere, action: previousMatch, keys: applicationKeys},
		{area: anywhere, action: showTimeline, keys: applicationKeys},
		{area: anywhere, action: showPlan, keys: applicationKeys},
		{area: anywhere, action: toggleDetails, keys: applicationKeys},
		{area: anywhere, action: showLiveOutput, description: "Follow the running output or see the shells", keys: applicationKeys},
		{area: anywhere, action: manageQueue, keys: applicationKeys},
		{area: anywhere, action: toggleSidebar, keys: applicationKeys},
		{area: anywhere, action: quitApp, description: "Leave Flame, press twice", keys: applicationKeys},
		{area: commandCategoryConversation, action: transcriptPrompt, description: "Return to the draft or the open decision", keys: transcriptKeys},
		{area: commandCategoryConversation, action: openReader, keys: transcriptKeys},
		{area: commandCategoryConversation, action: openSource, description: "Read the Markdown source", keys: transcriptKeys},
		{area: commandCategoryConversation, action: base.Copy, description: "Copy the selection or the entry", keys: transcriptKeys},
		{area: commandCategoryConversation, action: quoteSelection, description: "Quote the selection or the entry in the draft", keys: transcriptKeys},
		{area: commandCategoryConversation, action: reusePrompt, description: "Insert an earlier prompt without its files", keys: transcriptKeys},
		{area: commandCategoryConversation, action: copyMetadata, description: "Copy a command, path or entry ID", keys: transcriptKeys},
		{area: commandCategoryConversation, action: toggleDetails, description: "Expand or collapse the entry, or read a message", keys: transcriptKeys},
		{area: commandCategoryConversation, action: base.Expand, description: "Expand the entry", keys: transcriptKeys},
		{area: commandCategoryConversation, action: base.Collapse, description: "Collapse the entry", keys: transcriptKeys},
		{area: commandCategoryConversation, action: toggleFolds, description: "Expand or collapse everything", keys: transcriptKeys},
		{area: commandCategoryConversation, action: base.SelectPrev, description: "Select the previous entry", keys: transcriptKeys},
		{area: commandCategoryConversation, action: base.SelectNext, description: "Select the next entry", keys: transcriptKeys},
		{area: commandCategoryConversation, action: base.SelectFirst, description: "Select the first entry", keys: transcriptKeys},
		{area: commandCategoryConversation, action: base.SelectLast, description: "Select the last entry", keys: transcriptKeys},
		{area: commandCategoryConversation, action: previousTurn, description: "Select the previous prompt", keys: transcriptKeys},
		{area: commandCategoryConversation, action: nextTurn, description: "Select the next prompt", keys: transcriptKeys},
		{area: commandCategoryConversation, action: previousTurnTop, description: "Put the previous prompt at the top", keys: transcriptKeys},
		{area: commandCategoryConversation, action: nextTurnTop, description: "Put the next prompt at the top", keys: transcriptKeys},
		{area: commandCategoryConversation, action: scrollPageUp, description: "Scroll one page up", keys: applicationKeys},
		{area: commandCategoryConversation, action: scrollPageDown, description: "Scroll one page down", keys: applicationKeys},
		{area: commandCategoryConversation, action: halfPageUp, description: "Scroll half a page up", keys: transcriptKeys},
		{area: commandCategoryConversation, action: halfPageDown, description: "Scroll half a page down", keys: transcriptKeys},
		{area: commandCategoryConversation, action: base.ScrollUp, description: "Scroll one line up", keys: transcriptKeys},
		{area: commandCategoryConversation, action: base.ScrollDown, description: "Scroll one line down", keys: transcriptKeys},
		{area: commandCategoryConversation, action: scrollTop, description: "Go to the beginning", keys: applicationKeys},
		{area: commandCategoryConversation, action: scrollBottom, description: "Go to the latest output", keys: applicationKeys},
		{area: commandCategoryConversation, action: searchTranscript, keys: transcriptKeys},
		{area: commandCategoryConversation, action: nextMatch, keys: transcriptKeys},
		{area: commandCategoryConversation, action: previousMatch, keys: transcriptKeys},
		{area: commandCategoryConversation, action: commandPalette, keys: transcriptKeys},
		{area: "Approvals", action: alwaysApprove, keys: keys.decision},
		{area: modelsTitle, action: manageProviders, description: "Connect or change a model provider", keys: modelKeys},
		{area: providersTitle, action: testProvider, description: "Test the selected connection", keys: providerKeys},
		{area: providersTitle, action: disconnectProvider, description: "Remove the selected connection", keys: providerKeys},
		{area: shellPickerTitle, action: toggleRunningShells, description: "Show only running shells, or all", keys: shellKeys},
		{area: shellPickerTitle, action: stopShell, description: "Stop the selected shell", keys: shellKeys},
		{area: shellPickerTitle, action: releaseShell, description: "Discard the selected log", keys: shellKeys},
		{area: "Reader", action: base.ScrollUp, description: "Scroll up or extend the selection", keys: readerKeys},
		{area: "Reader", action: base.ScrollDown, description: "Scroll down or extend the selection", keys: readerKeys},
		{area: "Reader", action: base.ScrollBottom, description: "Follow the latest output", keys: readerKeys},
		{area: "Reader", action: readerSelect, description: "Select a line or return to an offscreen selection", keys: readerKeys},
		{area: "Reader", action: base.Copy, description: "Copy the selection or the whole page", keys: readerKeys},
		{area: "Reader", action: quoteSelection, description: "Quote the selection in the draft", keys: readerKeys},
		{area: "Reader", action: copyMetadata, description: "Copy a command, path or entry ID", keys: readerKeys},
		{area: "Reader", action: openSource, description: "Switch to Markdown, or to the details of a command", keys: readerKeys},
		{area: "Reader", action: searchTranscript, description: "Find text on this page", keys: readerKeys},
		{area: "Reader", action: nextMatch, keys: readerKeys},
		{area: "Reader", action: previousMatch, keys: readerKeys},
		{area: "Reader", action: clearSearch, description: "End the search", keys: readerKeys},
		{area: "Reader", action: stopShell, description: "Stop this shell", keys: readerKeys},
		{area: "Reader", action: releaseShell, description: "Discard this log", keys: readerKeys},
		{area: "Reader", action: backToList, description: "Return to the list", keys: readerKeys},
		{area: "Reader", action: base.Close, description: "Clear the selection or close the page", keys: readerKeys},
	}
	titles := make(map[keymap.Action]string)
	for _, command := range builtinCommands(currentWorkspacePath) {
		titles[command.Shortcut] = command.Descriptor.Title
	}

	current := commandCategoryComposer
	if a.shell.TranscriptFocused() {
		current = commandCategoryConversation
	}
	areas := []string{current}
	rows := make(map[string][]shortcutRow)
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
		area := definition.area
		if !slices.Contains(areas, area) {
			areas = append(areas, area)
		}
		rows[area] = append(rows[area], shortcutRow{
			area: area, key: bindings[0].String(), description: cmp.Or(definition.description, titles[definition.action]),
			others: formatKeySequences(bindings[1:], " / "),
		})
	}
	var grouped []shortcutRow
	for _, area := range areas {
		if len(rows[area]) == 0 {
			continue
		}
		if len(grouped) > 0 {
			grouped = append(grouped, shortcutRow{})
		}
		grouped = append(append(grouped, shortcutRow{area: area}), rows[area]...)
	}
	return grouped
}

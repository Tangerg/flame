package terminal

import (
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
)

func (a *app) Handle(event input.Event) bool {
	a.observeAttention(event)
	if key, ok := event.(input.Key); ok && key.Down() {
		a.status.notify("")
	}
	matched, handled := a.matchConfiguredAction(event)
	if handled {
		return true
	}
	if !matched {
		a.disarmConfirmation(event, "")
	}
	return a.handleUnboundEvent(event)
}

func (a *app) matchConfiguredAction(event input.Event) (matched, handled bool) {
	key, ok := event.(input.Key)
	if !ok || !key.Down() {
		return false, false
	}
	keys := a.keys.application
	if a.shell.TranscriptFocused() {
		keys = a.keys.reading
	}
	route := a.stack.Element()
	if a.stack.hasModal() {
		keys = a.keys.global
		if a.prompts.approvalDialog.Foreground() {
			keys, route = a.keys.approval, a.prompts.approvalPane.Element()
		} else if a.queueEditor.dialog.Foreground() {
			drawer := a.queueEditor.drawer
			if drawer.Editing() {
				keys, route = a.keys.queue.editor, drawer.editor.Element()
			} else {
				keys, route = a.keys.queue.list, drawer.list.Element()
			}
		} else if a.sessions.dashboardOpen() && a.sessions.dialog.Foreground() {
			keys = a.keys.dashboard
			pane := a.sessions.pane
			route = pane.picker.Element()
			if pane.dashboard.editor.Element().FocusedWithin() {
				route = pane.dashboard.editor.Element()
			}
		}
	}
	return a.keys.pending.Handle(keys, key, route.KeyboardLease().Valid, func(action keymap.Action) bool {
		a.disarmConfirmation(event, action)
		return a.handleConfiguredAction(action)
	})
}

func (a *app) handleConfiguredAction(action keymap.Action) bool {
	switch action {
	case base.Dismiss:
		if a.shell.PromptFocused() && a.completion.popup.Do(base.Dismiss) {
			return true
		}
		return a.handleEscape()
	case voiceInput:
		if a.voice != nil {
			a.voice.stop()
			return true
		}
	case quitApp:
		a.handleQuit()
		return true
	case cancelRun:
		switch {
		case a.search.bar.FocusedWithin():
			a.search.dismiss()
			return true
		case a.reviewReader.cancel() || a.reader.cancel():
			return true
		case a.confirm.dialog != nil && a.confirm.dialog.Foreground():
			a.confirm.dismiss()
			return true
		case a.screens.approvals.modes.dialog.Foreground():
			a.screens.approvals.modes.dialog.Dismiss()
			return true
		case a.screens.approvals.rules.dialog.Foreground():
			a.screens.approvals.rules.dialog.Dismiss()
			return true
		case a.prompts.approvalEditor != nil:
			a.prompts.dismissApprovalEditor()
			return true
		case a.shellPicker.dialog.Foreground():
			a.shellPicker.dialog.Dismiss()
			return true
		}
		if a.inputDialog != nil && a.inputDialog.Foreground() {
			a.inputDialog.Dismiss()
			return true
		}
		if a.voice != nil {
			a.voice.dialog.Dismiss()
			return true
		}
		if a.sessions.dashboardOpen() {
			if a.sessions.dialog.Foreground() {
				a.sessions.dismissCatalog()
			} else if a.sessions.review != nil {
				a.sessions.closeAgentReview()
			}
			return true
		}
		if a.queueEditor.dialog.Foreground() && a.queueEditor.drawer.Editing() {
			a.queueEditor.drawer.cancelEdit()
			return true
		}
		// Only the active form may interpret cancellation as a decision.
		if a.prompts.parked() {
			if a.shell.PromptFocused() && a.composer.recall != nil {
				a.prompt.leaveHistory()
			}
			return true
		}
		if a.queueEditor.dialog.Foreground() {
			a.runs.cancel()
		} else {
			a.handleCancelGesture()
		}
		return true
	}
	if a.stack.hasModal() {
		if a.prompts.approvalDialog.Foreground() {
			switch action {
			case approvalMode:
				return a.handleSessionAction(action)
			case alwaysApprove:
				a.runCommand(string(alwaysApprove), "", func() {})
				return true
			}
		}
		if a.queueEditor.dialog.Foreground() {
			return a.queueEditor.drawer.handleAction(action)
		}
		return a.sessions.dashboardOpen() && a.sessions.dialog.Foreground() && a.sessions.pane.handleDashboardAction(action)
	}
	if a.prompts.parked() {
		switch action {
		case scrollPageUp, scrollPageDown, scrollTop, scrollBottom, jumpTurn, toggleSidebar, showPlan, approvalMode, searchTranscript, clearSearch, nextMatch, previousMatch, toggleDetails, showShortcuts:
			return a.handleSessionAction(action)
		case sendPrompt, insertNewline, historyPrevious, historyNext, toggleMultiline, stashPrompt:
			if !a.shell.PromptFocused() {
				return false
			}
		default:
			return false
		}
	}
	if a.handleSessionAction(action) {
		return true
	}
	if !a.shell.PromptFocused() {
		return false
	}
	switch action {
	case sendPrompt:
		if _, _, selected := a.composer.Controller().Selection(); selected {
			return a.composer.Controller().Do(base.InsertNewline)
		}
		if a.completion.popup.Submit(a.completion.readyToRun()) {
			return true
		}
		a.submit()
		return true
	case steerPrompt:
		a.steerDraft()
		return true
	case insertNewline:
		return a.composer.Controller().Do(action)
	default:
		return a.handleHistoryAction(action)
	}
}

func (a *app) handleUnboundEvent(event input.Event) bool {
	if a.stack.hasModal() {
		return false
	}
	if a.shell.TranscriptFocused() {
		return a.handleTranscriptInput(event)
	}
	if !a.shell.PromptFocused() {
		return false
	}
	key, ok := event.(input.Key)
	if !ok {
		return a.prompt.handlePaste(event)
	}
	if !key.Down() {
		return false
	}
	if key.Code == input.Tab && a.prompts.parked() && key.Chord() == a.prompt.reviewKey() {
		if key.Transition == input.Press {
			a.prompt.resumeReview()
		}
		return true
	}
	if a.prompt.handlePaste(key) || a.prompt.handleSelection(key) || a.completion.popup.Handle(key) || a.prompt.acceptSuggestion(key) {
		return true
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case input.Up:
		if !a.prompts.parked() && a.composer.Controller().Empty() && a.queueEditor.openLatest() {
			return true
		}
		if a.composer.Controller().Empty() || a.composer.recall != nil {
			return a.prompt.moveHistory(1)
		}
	case input.Down:
		return a.prompt.moveHistory(-1)
	}
	return false
}

func (p *promptView) handleSelection(key input.Key) bool {
	editor := p.composer.Controller()
	start, end, selected := editor.Selection()
	if !selected {
		return false
	}
	action, _ := editor.Keys().ActionFor(key)
	switch action {
	case base.MoveLeft:
		editor.SetCursor(start)
	case base.MoveRight:
		editor.SetCursor(end)
	case base.KillToStart, base.KillToEnd, base.DeleteWordBack:
		return editor.DeleteSelection()
	default:
		return false
	}
	editor.SelectNone()
	return true
}

func (a *app) focusPrompt() bool {
	if err := a.shell.FocusPrompt(); err != nil {
		a.message("could not focus the prompt: " + err.Error())
		return false
	}
	return true
}

func (a *app) handleTranscriptInput(event input.Event) bool {
	if key, ok := event.(input.Key); ok && key.Down() {
		a.transcript.selection.Done()
		if action, found := a.transcript.keys.ActionFor(key); found {
			return a.handleTranscriptAction(action)
		}
	}
	if a.prompts.parked() {
		if key, ok := event.(input.Key); ok && key.Down() && key.Is(input.Tab, input.Shift) {
			if key.Transition == input.Press {
				a.prompt.resumeReview()
			}
			return true
		}
		return isPromptTextEvent(event)
	}
	if a.settings.UI.VimMode {
		return isPromptTextEvent(event)
	}
	if isPromptTextEvent(event) {
		if !a.focusPrompt() {
			return true
		}
		return a.prompt.handlePaste(event) || a.composer.Controller().Handle(event)
	}
	return false
}

func (a *app) handleTranscriptAction(action keymap.Action) bool {
	parked := a.prompts.parked()
	switch action {
	case searchTranscript, nextMatch, previousMatch, clearSearch:
		return a.handleSessionAction(action)
	case transcriptPrompt:
		if !parked {
			a.focusPrompt()
			return true
		}
		a.prompt.resumeReview()
		return true
	case commandPalette:
		if !parked {
			a.showCommandPalette()
		}
		return true
	case openReader:
		a.OpenReader()
		return true
	case quoteSelection:
		if !parked {
			a.quoteSelection()
		}
		return true
	case reusePrompt:
		if !parked {
			if user, ok := a.transcript.userTurn(a.transcript.selectedID()); ok && user.prompt != "" && a.focusPrompt() {
				a.composer.Controller().Insert(user.prompt)
			}
		}
		return true
	case openSource:
		if _, ok := a.transcript.selectedBlock().(*markdownBlock); ok {
			a.openTranscriptReader(readerMarkdown)
		}
		return true
	case toggleDetails:
		if a.transcript.selectedDisclosure() != disclosureFixed {
			return a.transcript.Do(action)
		}
		a.OpenReader()
		return true
	default:
		return a.transcript.Do(action)
	}
}

func (a *app) disarmConfirmation(event input.Event, action keymap.Action) {
	switch event := event.(type) {
	case input.Key:
		if !event.Down() {
			return
		}
		a.prompt.clearNotice()
		if (a.confirmation.Armed(confirmClearDraft) || a.confirmation.Armed(confirmTimeline)) && action == base.Dismiss {
			return
		}
		if a.confirmation.Armed(confirmNewSession) && action == newSession {
			return
		}
		if a.confirmation.Armed(confirmQuit) && action == quitApp {
			return
		}
	case input.Paste:
	case input.Mouse:
		if event.Action != input.MouseDown {
			return
		}
	default:
		return
	}
	a.confirmation.Reset()
}

func (a *app) handleEscape() bool {
	if a.shell.TranscriptFocused() && a.transcript.selection.Active() {
		a.transcript.selection.Clear()
		return true
	}
	if a.shell.PromptFocused() {
		if _, _, selected := a.composer.Controller().Selection(); selected {
			a.composer.Controller().SelectNone()
			return true
		}
		if a.composer.recall != nil {
			a.prompt.leaveHistory()
			return true
		}
		if a.prompt.dismissSuggestion() {
			return true
		}
	}
	if a.transcript.search.Query() != "" {
		a.search.clear()
		return true
	}
	if a.prompts.parked() {
		if a.shell.TranscriptFocused() {
			a.focusPrompt()
		} else if err := a.shell.FocusTranscript(); err != nil {
			a.message("could not focus the conversation: " + err.Error())
		}
		return true
	}
	if a.runs.conversation().Busy() || a.operations.Active(inputPreparationOperation) {
		a.confirmation.Reset()
		cancel := formatKeyBindings(a.keys.application, cancelRun, " or ")
		label := "use " + cancel + " to cancel"
		if !a.composer.Controller().Empty() && !a.operations.Active(inputPreparationOperation) {
			label = "use " + cancel + " to clear draft, repeat to cancel"
		}
		a.prompt.flash(label, 2*time.Second)
		return true
	}
	if a.composer.Controller().Empty() {
		if a.transcript.content.Len() == 0 {
			return true
		}
		if a.confirmation.Confirm(confirmTimeline, time.Now()) {
			a.ShowTimeline()
		} else {
			a.prompt.flash("press Esc again for the timeline", confirmationWindow)
		}
		return true
	}
	if !a.shell.PromptFocused() {
		a.confirmation.Reset()
		return false
	}
	if !a.confirmation.Confirm(confirmClearDraft, time.Now()) {
		a.prompt.flash("press Esc again to stash the draft", confirmationWindow)
		return true
	}
	if err := a.composer.stashPrompt(); err != nil {
		a.message(err.Error())
	}
	return true
}

func (a *app) handleQuit() {
	if !a.confirmation.Confirm(confirmQuit, time.Now()) {
		a.prompt.flash("repeat "+formatKeyBindings(a.keys.application, quitApp, " or ")+" to quit", confirmationWindow)
		return
	}
	a.loop.Quit()
}

func isPromptTextEvent(event input.Event) bool {
	if paste, ok := event.(input.Paste); ok {
		return paste.Text != ""
	}
	key, ok := event.(input.Key)
	return ok && key.Typed() != ""
}

func (a *app) handleCancelGesture() {
	if a.prompts.answering() || a.operations.Active(inputPreparationOperation) {
		a.runs.cancel()
		return
	}
	if a.lifecycle.cancelSessionChange() {
		return
	}
	if a.composer.recall != nil {
		a.prompt.leaveHistory()
		return
	}
	message, err := a.composer.message()
	if err != nil {
		a.message(err.Error())
		return
	}
	if !message.IsEmpty() {
		if err := a.composer.moveDraftToHistory(message); err != nil {
			a.message("draft clear blocked: " + err.Error())
			return
		}
		label := "draft cleared"
		if a.runs.conversation().Busy() {
			label += " · repeat " + formatKeyBindings(a.keys.application, cancelRun, " or ") + " to cancel"
		}
		a.flashPrompt(label)
		return
	}
	a.runs.cancel()
}

func (a *app) handleSessionAction(action keymap.Action) bool {
	switch action {
	case newSession:
		if !a.confirmation.Confirm(confirmNewSession, time.Now()) {
			a.prompt.flash("repeat "+formatKeyBindings(a.keys.application, newSession, " or ")+" for a new session", confirmationWindow)
			return true
		}
		a.runCommand("new", "", func() {})
		return true
	case toggleMultiline:
		a.toggleMultiline()
		return true
	case promptHistory:
		a.showPromptHistory()
		return true
	case commandPalette:
		a.showCommandPalette()
		return true
	case showShortcuts:
		a.ShowShortcuts()
		return true
	case showSessions:
		a.sessions.showCatalog(nil)
		return true
	case showDashboard:
		a.showDashboard()
		return true
	case toggleSidebar:
		a.toggleSidebar()
		return true
	case showPlan:
		a.showPlan()
		return true
	case showLiveOutput:
		if entry := a.transcript.liveEntry(); entry != nil {
			a.readEntry(entry, readerOutput)
		} else {
			a.showShells()
		}
		return true
	case jumpTurn:
		a.showTurns()
		return true
	case showTimeline:
		a.ShowTimeline()
		return true
	case voiceInput:
		if err := a.startVoice(); err != nil {
			a.message(err.Error())
		}
		return true
	case approvalMode:
		a.runCommand("approval", "", func() {})
		return true
	case chooseModel, editPrompt, stashPrompt, attachFile, manageAttachments:
		return a.handlePromptAction(action)
	case searchTranscript:
		a.search.show()
		return true
	case clearSearch:
		a.search.clear()
		return true
	case manageQueue:
		a.queueEditor.ShowQueue()
		return true
	case toggleDetails:
		a.ToggleToolDetails()
		return true
	case nextMatch:
		a.search.step(1)
		return true
	case previousMatch:
		a.search.step(-1)
		return true
	case scrollPageUp, scrollPageDown, scrollTop, scrollBottom:
		if a.completion.popup.Open() {
			return false
		}
		if a.shell.PromptFocused() && a.composer.recall != nil {
			switch action {
			case scrollPageUp:
				return a.prompt.moveHistory(historyPanelRows)
			case scrollPageDown:
				return a.prompt.moveHistory(-historyPanelRows)
			}
		}
		return a.transcript.Scroll(action)
	default:
		return false
	}
}

func (a *app) toggleMultiline() {
	p := a.prompt
	send, newline := p.keys.Keys(sendPrompt), p.keys.Keys(insertNewline)
	if len(send) == 0 || len(newline) == 0 {
		a.message("bind both send and newline to use multiline mode")
		return
	}
	p.keys.Rebind(sendPrompt, newline...)
	p.keys.Rebind(insertNewline, send...)
	p.multiline = !p.multiline
	label := "Multiline off"
	if p.multiline {
		label = "Multiline on"
	}
	a.message(label + " · " + formatKeyBindings(p.keys, sendPrompt, " or ") + " to send")
}

func (a *app) steerDraft() {
	message, err := a.composer.message()
	if err != nil {
		a.message(err.Error())
		return
	}
	if _, _, command := parseSlashCommand(message.Text); command || !message.HasTextInput() {
		a.message("write an instruction to steer the running turn")
		return
	}
	a.runCommand("steer", message.Text, func() {})
}

func (a *app) handlePromptAction(action keymap.Action) bool {
	if !a.shell.PromptFocused() {
		return false
	}
	if action == attachFile || action == manageAttachments {
		name := "attach"
		if action == manageAttachments {
			name = "attachments"
		}
		a.runCommand(name, "", func() {})
		return true
	}
	if action == chooseModel {
		a.screens.options.ChooseModel()
		return true
	}
	if action == stashPrompt {
		if err := a.composer.toggleStash(); err != nil {
			a.message(err.Error())
		}
		return true
	}
	if err := a.composer.editExternally(); err != nil {
		a.message(err.Error())
	}
	return true
}

func (a *app) handleHistoryAction(action keymap.Action) bool {
	switch action {
	case historyPrevious:
		if !a.prompt.moveHistory(1) {
			a.composer.Controller().MoveUp()
		}
		return true
	case historyNext:
		if !a.prompt.moveHistory(-1) {
			a.composer.Controller().MoveDown()
		}
		return true
	default:
		return false
	}
}

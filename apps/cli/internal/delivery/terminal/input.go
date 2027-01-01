package terminal

import (
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// observeInput follows what the user does besides typing keys.
func (a *app) observeInput(event input.Event) {
	if _, key := event.(input.Key); key {
		return
	}
	a.observeAttention(event)
	a.disarmConfirmation(event, "")
}

func (a *app) handleKey(key input.Key) bool {
	a.observeAttention(key)
	a.status.dropReadNotice()
	matched, handled := a.matchConfiguredAction(key)
	if handled {
		return true
	}
	if !matched {
		a.disarmConfirmation(key, "")
	}
	switch {
	case a.stack.HasModal():
		return false
	case a.shell.TranscriptFocused():
		return a.handleTranscriptKey(key)
	default:
		return a.shell.PromptFocused() && a.handlePromptKey(key)
	}
}

func (a *app) matchConfiguredAction(key input.Key) (matched, handled bool) {
	keys := a.keys.application
	if a.shell.TranscriptFocused() {
		keys = a.keys.reading
	}
	route := a.stack.Element()
	if a.stack.HasModal() {
		keys = a.keys.global
		if sheet := a.prompts.sheet(); sheet != nil && sheet.Foreground() {
			keys, route = a.keys.decision, sheet.Element()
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
		a.disarmConfirmation(key, action)
		return a.handleConfiguredAction(action)
	})
}

func (a *app) handleConfiguredAction(action keymap.Action) bool {
	switch action {
	case base.Dismiss:
		if a.shell.PromptFocused() && a.composer.popup.Do(base.Dismiss) {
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
		if a.search.bar.FocusedWithin() {
			a.search.dismiss()
			return true
		}
		if a.reviewReader.cancel() || a.reader.cancel() || a.stack.LeaveDialog() {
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
		if sheet := a.prompts.sheet(); sheet != nil && sheet.Foreground() {
			a.prompts.decline()
		} else if a.queueEditor.dialog.Foreground() {
			a.runs.cancel()
		} else {
			a.handleCancelGesture()
		}
		return true
	}
	if a.stack.HasModal() {
		if sheet := a.prompts.sheet(); sheet != nil && sheet.Foreground() {
			return a.handleDecisionAction(action)
		}
		if a.queueEditor.dialog.Foreground() {
			return a.queueEditor.drawer.handleAction(action)
		}
		return a.sessions.dashboardOpen() && a.sessions.dialog.Foreground() && a.sessions.pane.handleDashboardAction(action)
	}
	if key := a.prompt.reviewKey(); action == chooseModel && a.prompts.parked() && key == input.Shift.With(input.Tab) {
		// Completion needs Tab, so this key leads to the request.
		return false
	}
	if a.handleSessionAction(action) {
		return true
	}
	if !a.shell.PromptFocused() {
		return false
	}
	switch action {
	case sendPrompt, steerPrompt:
		if a.completion.submit(action) {
			return true
		}
		if action == steerPrompt {
			a.steerDraft()
		} else {
			a.submit()
		}
		return true
	case insertNewline:
		return a.composer.Controller().Do(action)
	default:
		return a.handleHistoryAction(action)
	}
}

// handleDecisionAction runs what goes on beside an open request.
func (a *app) handleDecisionAction(action keymap.Action) bool {
	approving := a.prompts.approval != nil
	switch action {
	case showDashboard:
		return a.handleSessionAction(action)
	case showSessions:
		// The same key restores edited arguments.
		return a.prompts.approvalOverride == nil && a.handleSessionAction(action)
	case approvalMode:
		return approving && a.handleSessionAction(action)
	case alwaysApprove:
		if approving {
			a.runCommand(string(alwaysApprove), "", func() {})
		}
		return approving
	default:
		return false
	}
}

func (a *app) handlePromptKey(key input.Key) bool {
	if key.Code == input.Tab && a.prompts.parked() && key.Chord() == a.prompt.reviewKey() {
		if key.Transition == input.Press {
			a.prompt.resumeReview()
		}
		return true
	}
	if a.prompt.handleEdit(key) || a.composer.popup.Bindings().Handle(key) || a.prompt.acceptSuggestion(key) {
		return true
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case input.Up:
		if a.composer.Controller().Empty() && a.queueEditor.openLatest() {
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

func (a *app) focusPrompt() bool {
	if err := a.shell.FocusPrompt(); err != nil {
		warnFailed(a.status, "focus the prompt", err)
		return false
	}
	return true
}

func (a *app) handleTranscriptKey(key input.Key) bool {
	a.transcript.selection.Done()
	if matched, handled := runBound(a.transcript.keys, key, a.handleTranscriptAction); matched {
		return handled
	}
	if a.prompts.parked() && key.Is(input.Tab, input.Shift) {
		if key.Transition == input.Press {
			a.prompt.resumeReview()
		}
		return true
	}
	if key.Typed() == "" {
		return false
	}
	// Text typed at the conversation starts or continues the draft.
	if a.readsOnly() || !a.focusPrompt() {
		return true
	}
	return a.prompt.handleEdit(key) || a.composer.Controller().Bindings().Handle(key)
}

// readsOnly reports whether typing at the conversation leaves the draft alone.
func (a *app) readsOnly() bool { return a.settings.UI.VimMode }

func (a *app) handlePaste(event scene.Event) scene.EventResult {
	paste, ok := event.Input().(input.Paste)
	if !ok || !a.shell.PromptFocused() && (!a.shell.TranscriptFocused() || paste.Text == "") {
		return event.Result(false)
	}
	if a.shell.PromptFocused() || !a.readsOnly() && a.focusPrompt() {
		a.prompt.insertPaste(paste.Text)
	}
	return event.Result(true)
}

func (a *app) handleTranscriptAction(action keymap.Action) bool {
	switch action {
	case searchTranscript, nextMatch, previousMatch, clearSearch, commandPalette:
		return a.handleSessionAction(action)
	case transcriptPrompt:
		if a.prompts.parked() {
			a.prompt.resumeReview()
		} else {
			a.focusPrompt()
		}
		return true
	case openReader:
		a.OpenReader()
		return true
	case quoteSelection:
		a.quoteSelection()
		return true
	case reusePrompt:
		if user, ok := a.transcript.userTurn(a.transcript.selectedID()); ok && user.prompt != "" && a.focusPrompt() {
			a.composer.Controller().Insert(user.prompt)
		}
		return true
	case openSource:
		if _, ok := a.transcript.selectedBlock().(*markdownBlock); ok {
			a.openTranscriptReader(readerSource)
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
	now := time.Now()
	switch event := event.(type) {
	case input.Key:
		if !event.Down() {
			return
		}
		a.prompt.clearNotice()
		if (a.confirmation.Armed(confirmClearDraft, now) || a.confirmation.Armed(confirmTimeline, now)) && action == base.Dismiss {
			return
		}
		if a.confirmation.Armed(confirmNewSession, now) && action == newSession {
			return
		}
		if a.confirmation.Armed(confirmQuit, now) && action == quitApp {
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
	if a.confirmation.Armed(confirmQuit, now) {
		a.stack.Element().Invalidate()
	}
	a.confirmation.Reset()
}

func (a *app) handleEscape() bool {
	if a.shell.TranscriptFocused() && a.transcript.selection.Active() {
		a.transcript.selection.Clear()
		return true
	}
	if a.shell.PromptFocused() {
		if a.composer.editSelection(base.Dismiss) {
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
			warnFailed(a.status, "focus the conversation", err)
		}
		return true
	}
	if a.runs.stoppable() {
		a.confirmation.Reset()
		a.prompt.showNotice(a.cancelHint(false), 2*time.Second)
		return true
	}
	if a.composer.Controller().Empty() {
		if a.transcript.content.Len() == 0 {
			return true
		}
		if a.confirmation.Confirm(confirmTimeline, time.Now()) {
			a.ShowTimeline()
		} else {
			a.prompt.flash("press Esc again for the timeline", confirmTimeline.window())
		}
		return true
	}
	if !a.shell.PromptFocused() {
		a.confirmation.Reset()
		return false
	}
	if !a.confirmation.Confirm(confirmClearDraft, time.Now()) {
		a.prompt.flash("press Esc again to stash the draft", confirmClearDraft.window())
		return true
	}
	if err := a.composer.stashPrompt(); err != nil {
		a.status.Warn(err.Error())
	}
	return true
}

func (a *app) handleQuit() {
	switch {
	case a.confirmation.Confirm(confirmQuit, time.Now()):
		a.loop.Quit()
	case a.stack.HasModal():
		a.stack.Element().Invalidate()
		a.after(confirmQuit.window(), a.stack.Element().Invalidate)
	default:
		a.prompt.flash(a.repeatToQuit(), confirmQuit.window())
	}
}

func (a *app) repeatToQuit() string {
	if !a.confirmation.Armed(confirmQuit, time.Now()) {
		return ""
	}
	return "repeat " + formatKeyBindings(a.keys.application, quitApp, " or ") + " to quit"
}

func (a *app) handleCancelGesture() {
	if a.runs.preparingSteer() {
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
		a.status.Warn(err.Error())
		return
	}
	if !message.IsEmpty() {
		if err := a.composer.moveDraftToHistory(message); err != nil {
			warnFailed(a.status, "clear the draft", err)
			return
		}
		a.prompt.showNotice(a.cancelHint(true), control.NoticeTime)
		return
	}
	a.runs.cancel()
}

// The Run may end or give way to a queued prompt while the hint is visible.
func (a *app) cancelHint(cleared bool) promptNotice {
	run := a.runs.session.runID()
	keys := formatKeyBindings(a.keys.application, cancelRun, " or ")
	key := control.FirstKey(a.keys.application, cancelRun)
	title := func(room int) string {
		active := key != "" && a.offersStop() && a.runs.session.runID() == run
		switch {
		case cleared:
			label := "draft cleared"
			full := label
			if active {
				full += " · repeat " + keys + " to stop"
			}
			return control.FitLabel(room, full, label, "cleared", "empty")
		case !active:
			return ""
		case a.cancelClearsDraft():
			return control.FitLabel(room, "use "+keys+" to clear draft, repeat to stop", key+" clears draft", key+" clear")
		default:
			return control.FitLabel(room, "use "+keys+" to stop", key+" stop")
		}
	}
	return promptNotice{title: title}
}

func (a *app) handleSessionAction(action keymap.Action) bool {
	switch action {
	case newSession:
		if !a.confirmation.Confirm(confirmNewSession, time.Now()) {
			a.prompt.flash("repeat "+formatKeyBindings(a.keys.application, newSession, " or ")+" for a new session", confirmNewSession.window())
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
			a.status.Warn(err.Error())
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
		if a.composer.popup.Open() {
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
		a.status.Warn("bind both send and newline to use multiline mode")
		return
	}
	p.keys.Rebind(sendPrompt, newline...)
	p.keys.Rebind(insertNewline, send...)
	p.multiline = !p.multiline
	label := "Multiline off"
	if p.multiline {
		label = "Multiline on"
	}
	label += " · " + control.FirstKey(p.keys, sendPrompt) + " to send"
	// A visible draft already shows the new mode and send key. Keep a
	// second explanation out of the space used by the last reply.
	switch {
	case densityForShell(a.loop.Size()).usesMinimalPrompt():
		a.status.Tell(label)
	case p.composer.Controller().Empty() || p.transcript.Focused() || p.interrupts.parked():
		a.flashPrompt(label)
	default:
		p.clearNotice()
	}
}

func (a *app) steerDraft() {
	current := a.runs.session
	if current.waiting() {
		a.status.Warn("the agent is waiting for your answer, " + control.FirstKey(a.keys.application, sendPrompt) + " queues this message")
		return
	}
	if current.steerCondition() == "" {
		// Nothing reads it before the next prompt.
		a.submit()
		return
	}
	message, err := a.composer.message()
	if err != nil {
		a.status.Warn(err.Error())
		return
	}
	if _, _, command := parseSlashCommand(message.Text); command || !message.HasTextInput() {
		a.status.Warn("write an instruction to steer the running turn")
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
			a.status.Warn(err.Error())
		}
		return true
	}
	if err := a.composer.editExternally(); err != nil {
		a.status.Warn(err.Error())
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

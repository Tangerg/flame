package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
)

type agentTarget struct {
	sessionID string
	workspace string
}

func (d *agentDashboard) saveDraft() {
	if d.target == (agentTarget{}) {
		return
	}
	if d.editor.Controller().Empty() {
		delete(d.drafts, d.target)
	} else {
		d.drafts[d.target] = d.editor.Controller().Snapshot()
	}
}

// setAside keeps the draft for the next dashboard. Its target goes with it, so
// closing twice cannot replace the kept draft with an empty one.
func (d *agentDashboard) setAside() {
	d.saveDraft()
	d.target = agentTarget{}
	d.editor.Controller().Session().Reset("")
}

func (d *agentDashboard) replaceDraft(message authoring.Message) {
	installMessage(d.editor.Controller(), message)
}

func (d *agentDashboard) selectTarget(target agentTarget) {
	if target == d.target {
		return
	}
	d.saveDraft()
	d.target = target
	d.editor.Controller().Restore(d.drafts[target])
	delete(d.drafts, target)
}

func (d *agentDashboard) focusEditor() bool {
	if err := d.editor.Element().RequestFocusFirst(); err != nil {
		warnFailed(d.notices, "focus the reply", err)
		return false
	}
	return true
}

func (d *agentDashboard) dispatchIn(workspace string) {
	d.workspace = workspace
	d.selectTarget(agentTarget{workspace: workspace})
	d.focusEditor()
}

func (s *sessionCenterPane) focusOverview() {
	d := s.dashboard
	d.selectTarget(agentTarget{sessionID: s.previewID})
	if err := s.picker.Query().Element().RequestFocusFirst(); err != nil {
		warnFailed(d.notices, "focus the list", err)
	}
}

func (s *sessionCenterPane) searchAgents(active bool) {
	s.dashboard.searching = active
	if !active {
		s.picker.Reset()
	}
}

func (s *sessionCenterPane) canChooseWorktree() bool {
	d := s.dashboard
	if d.chooseWorktree == nil {
		return false
	}
	if d.editor.Element().FocusedWithin() {
		return d.editor.Controller().Empty()
	}
	return s.picker.Query().Empty()
}

func (s *sessionCenterPane) replyAgent() (conversation.Card, bool) {
	target := s.dashboard.target.sessionID
	session, ok := chosenSession(s.picker.List().Current())
	return session, ok && target != "" && session.ID == target
}

func (s *sessionCenterPane) submitAgentInput(attach bool) {
	d := s.dashboard
	d.notices.Tell("")
	message, err := d.editor.message()
	if err != nil {
		d.notices.Warn(err.Error())
		return
	}
	target := d.target
	name, argument, command := parseSlashCommand(message.Text)
	if target.workspace == "" {
		session, ok := s.replyAgent()
		if !ok {
			d.notices.Warn(errNoAgentSelected.Error())
			return
		}
		if message.IsEmpty() {
			if _, visible := chosenSession(s.picker.List().PresentedCurrent()); visible {
				s.picker.List().Do(base.Activate)
			}
			return
		}
		if !command && message.HasInput() && session.Activity == protocol.SessionStatusWaiting {
			lease := d.editor.Element().KeyboardLease()
			warning := control.NewWarning("return to the list to review pending decisions")
			warning.Valid = func() bool {
				current, ok := s.replyAgent()
				return lease.Valid() && ok && current.Activity == protocol.SessionStatusWaiting
			}
			s.show(warning)
			return
		}
	}
	if !message.HasInput() {
		return
	}
	if command {
		editor := d.editor.Controller()
		at := editor.Target()
		d.runCommand(name, argument, func() {
			d.replaceDraft(message.WithText(""))
		})
		d.said.BindDraft(editor, at)
		return
	}
	if err := d.send(target, message, attach); err != nil {
		d.notices.Warn(err.Error())
		return
	}
	d.editor.Controller().Restore(base.EditorSnapshot{})
	delete(d.drafts, target)
}

func (s *sessionCenterPane) handleDashboardAction(action keymap.Action) bool {
	d := s.dashboard
	if d.openingReview != nil {
		d.openingReview = nil
		s.group.Element().Invalidate()
		if action == agentBack {
			return true
		}
	}
	editing := d.editor.Element().FocusedWithin()
	switch {
	case action == showDashboard:
		s.dismiss()
	case action == showShortcuts:
		d.runCommand("shortcuts", "", func() {})
	case action == commandPalette:
		d.runCommand(paletteCommand, "", func() {})
	case action == newSession:
		d.dispatchIn(d.workspace)
	case action == searchTranscript:
		s.focusOverview()
		s.searchAgents(editing || !d.searching && s.picker.Query().Empty())
	case editing && action == voiceInput:
		d.runCommand("voice", "", func() {})
	case editing && action == insertNewline:
		return d.editor.Controller().Do(action)
	case editing && (action == sendPrompt || action == agentOpenAfterSend):
		if !d.completion.submit(action) {
			s.submitAgentInput(action == agentOpenAfterSend)
		}
	case action == agentSwitch:
		if editing && d.editor.popup.Submit(false) {
			return true
		}
		selected, ok := chosenSession(s.picker.List().PresentedCurrent())
		switch {
		case editing:
			s.focusOverview()
		case !ok && s.picker.List().Shown() != 0:
			return true
		case !ok:
			d.dispatchIn(d.workspace)
		case selected.Activity == protocol.SessionStatusWaiting:
			d.review()
		default:
			d.selectTarget(agentTarget{sessionID: s.previewID})
			d.focusEditor()
		}
	case action == agentBack:
		if editing && (d.editor.popup.Do(base.Dismiss) || d.editor.editSelection(base.Dismiss)) {
			return true
		}
		switch {
		case editing:
			s.focusOverview()
		case d.searching || !s.picker.Query().Empty():
			s.searchAgents(false)
		default:
			s.dismiss()
		}
	case editing && action == agentAttach:
		d.runCommand("attach", "", func() {})
	case action == agentWorkspace:
		d.chooseWorkspace()
	case action == agentWorktree && s.canChooseWorktree():
		d.chooseWorktree()
	case action == agentMore && !editing:
		s.loadMore()
	case editing && (d.target.workspace != "" || action == agentPending):
		return false
	default:
		return s.agentListAction(action)
	}
	return true
}

func (s *sessionCenterPane) agentListAction(action keymap.Action) bool {
	d := s.dashboard
	session, selected := chosenSession(s.picker.List().PresentedCurrent())
	switch action {
	case agentGroup:
		s.toggleGrouping()
	case agentStop:
		if request, ok := s.stopTarget(session); selected && ok {
			d.stopRun(session, request)
		} else if selected && session.Activity == protocol.SessionStatusIdle {
			s.delete(session)
		}
	case agentFavorite:
		if selected {
			s.toggleFavorite(session)
		}
	case agentRename:
		if selected {
			s.rename(session)
		}
	case agentPending:
		d.reviewOpenings()
	default:
		return false
	}
	return true
}

// handleKey reads a key before the search field and the list do.
func (s *sessionCenterPane) handleKey(key input.Key) bool {
	if s.dashboardKey(key) {
		return true
	}
	if s.dashboard.editor.Element().FocusedWithin() {
		return false
	}
	_, handled := runBound(s.keys, key, s.act)
	return handled
}

func (s *sessionCenterPane) dashboardKey(key input.Key) bool {
	d := s.dashboard
	editing := d.editor.Element().FocusedWithin()
	if editing && d.editor.popup.Bindings().Handle(key) {
		return true
	}
	if editing {
		if d.editor.Controller().Empty() && (key.Is(input.Up, 0) || key.Is(input.Down, 0)) {
			d.selectTarget(agentTarget{sessionID: s.previewID})
			return s.picker.List().Bindings().Handle(key)
		}
		return false
	}
	if !s.picker.Query().Empty() {
		return false
	}
	if key.Rune == '?' && (key.Mods == 0 || key.Mods == input.Shift) {
		if key.Transition == input.Press {
			s.handleDashboardAction(showShortcuts)
		}
		return true
	}
	if d.searching || key.Mods != 0 {
		return false
	}
	if key.Rune == '/' {
		if key.Transition == input.Repeat {
			return true
		}
		if d.vim {
			s.searchAgents(true)
			return true
		}
		if d.target == (agentTarget{}) {
			d.selectTarget(agentTarget{workspace: d.workspace})
		}
		if !d.editor.Controller().Empty() {
			d.runCommand(paletteCommand, "", func() {})
			return true
		}
		if d.focusEditor() {
			d.editor.Controller().Insert(commandPrefix)
		}
		return true
	}
	if !d.vim {
		return false
	}
	switch key.Rune {
	case 'j':
		return s.picker.List().Do(base.SelectNext)
	case 'k':
		return s.picker.List().Do(base.SelectPrev)
	case 'i':
		if key.Transition == input.Press {
			session, visible := chosenSession(s.picker.List().PresentedCurrent())
			if !visible {
				return true
			}
			if session.Activity == protocol.SessionStatusWaiting {
				d.review()
			} else {
				d.focusEditor()
			}
		}
		return true
	}
	return false
}

func (s *sessionCenterPane) toggleGrouping() {
	s.dashboard.byWorkspace = !s.dashboard.byWorkspace
	s.refreshRows()
}

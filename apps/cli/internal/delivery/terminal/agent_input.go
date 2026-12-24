package terminal

import (
	"fmt"
	"image"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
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
	editor := d.editor.Controller()
	switch {
	case target.workspace != "":
		editor.SetPlaceholder("Dispatch a new agent")
	case target.sessionID != "":
		editor.SetPlaceholder("Reply to this agent")
	default:
		editor.SetPlaceholder("Select an agent to reply")
	}
}

func (d *agentDashboard) focusEditor() bool {
	if err := d.editor.Element().RequestFocusFirst(); err != nil {
		d.notice("focus agent input: " + err.Error())
		return false
	}
	return true
}

func (d *agentDashboard) dispatchIn(workspace string) {
	d.workspace = workspace
	d.help = false
	d.selectTarget(agentTarget{workspace: workspace})
	d.focusEditor()
}

func (s *sessionCenterPane) focusOverview() {
	d := s.dashboard
	d.selectTarget(agentTarget{sessionID: s.previewID})
	if err := s.picker.Query().Element().RequestFocusFirst(); err != nil {
		d.notice("focus agent list: " + err.Error())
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

func (s *sessionCenterPane) submitAgentInput(attach bool) {
	d := s.dashboard
	message, err := d.editor.message()
	if err != nil {
		d.notice(err.Error())
		return
	}
	target := d.target
	name, argument, command := parseSlashCommand(message.Text)
	if target.workspace == "" {
		session, ok := s.picker.List().Current()
		if !ok || session.ID != target.sessionID {
			d.notice("select an agent to reply")
			return
		}
		if message.IsEmpty() {
			if _, visible := s.picker.List().PresentedCurrent(); visible {
				s.picker.List().Do(base.Activate)
			}
			return
		}
		if !command && session.Status == protocol.SessionStatusWaiting {
			d.notice("return to the list to review pending decisions")
			return
		}
	}
	if !message.HasInput() {
		return
	}
	if command {
		d.runCommand(name, argument, func() {
			d.replaceDraft(message.WithText(""))
		})
		return
	}
	if err := d.send(target, message, attach); err != nil {
		d.notice(err.Error())
		return
	}
	d.editor.Controller().Restore(base.EditorSnapshot{})
	delete(d.drafts, target)
}

func (s *sessionCenterPane) handleDashboardAction(action keymap.Action) bool {
	d := s.dashboard
	editing := d.editor.Element().FocusedWithin()
	switch {
	case action == showDashboard:
		s.dismiss()
	case action == commandPalette:
		d.runCommand("help", "", func() {})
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
		if !d.completion.submit() {
			s.submitAgentInput(action == agentOpenAfterSend)
		}
	case action == agentSwitch:
		if editing && d.editor.popup.Submit(false) {
			return true
		}
		selected, ok := s.picker.List().PresentedCurrent()
		switch {
		case editing:
			s.focusOverview()
		case !ok && s.picker.List().Shown() != 0:
			return true
		case !ok:
			d.dispatchIn(d.workspace)
		case selected.Status == protocol.SessionStatusWaiting:
			d.review()
		default:
			d.help = false
			d.selectTarget(agentTarget{sessionID: s.previewID})
			d.focusEditor()
		}
	case action == agentBack:
		if editing && d.editor.popup.Do(base.Dismiss) {
			return true
		}
		switch {
		case d.help:
			d.help = false
			s.Element().Invalidate()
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
		if s.loadMore != nil {
			s.loadMore()
		}
	case editing && (d.target.workspace != "" || action == agentPending):
		return false
	default:
		return s.agentListAction(action)
	}
	return true
}

func (s *sessionCenterPane) agentListAction(action keymap.Action) bool {
	d := s.dashboard
	session, selected := s.picker.List().PresentedCurrent()
	switch action {
	case agentGroup:
		s.toggleGrouping()
	case agentStop:
		if selected && session.Status == protocol.SessionStatusRunning && d.activeRunID != "" {
			d.stopRun(session, d.activeRunID)
		} else if selected && session.Status == protocol.SessionStatusIdle {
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

func (s *sessionCenterPane) handleDashboardKey(key input.Key) bool {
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
			d.help = !d.help
			s.Element().Invalidate()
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
			d.runCommand("help", "", func() {})
			return true
		}
		d.help = false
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
			if _, visible := s.picker.List().PresentedCurrent(); !visible {
				return true
			}
			if len(d.waiting) != 0 {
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

func (s *sessionCenterPane) inputBox() kit.Box {
	return kit.Box{Theme: s.theme, Frame: kit.Frame{Padding: layout.Symmetric(0, 1), FooterAlign: layout.End}}
}

func (s *sessionCenterPane) agentInput() scene.Element {
	d := s.dashboard
	box := s.inputBox()
	group := scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: d.editor.Element()}},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			if space.Y <= box.Overhead().Y {
				return []image.Rectangle{{Max: space.Point}}
			}
			return []image.Rectangle{box.InnerRect(space.Point)}
		},
		Element: scene.ElementConfig{Paint: func(frame scene.Frame) {
			if _, h := frame.Size(); h <= box.Overhead().Y {
				return
			}
			panel := box
			if d.editor.Element().FocusedWithin() {
				panel.Theme.Border = s.theme.Accent
			}
			if d.target.workspace != "" {
				panel.Title = "+ New Agent · " + statusLineText(d.target.workspace)
				panel.Footer = d.model
			} else if session, ok := s.picker.List().Current(); ok {
				label := "Reply"
				if session.Status == protocol.SessionStatusRunning {
					label = "Queue reply"
				}
				panel.Title = label + " · " + d.title(session)
				if session.Status == protocol.SessionStatusWaiting {
					panel.Title = "Decision pending"
				}
				if n := d.queue.WaitingCount(session.ID); n > 0 {
					panel.Footer = fmt.Sprintf("%d queued", n)
				} else {
					panel.Footer = session.Model
				}
			}
			if count := len(d.editor.Controller().Elements()); count != 0 {
				panel.Footer = joinStatusLabels(fmt.Sprintf("%d attached", count), panel.Footer)
			}
			panel.Draw(frame.View)
		}},
	})
	return group.Element()
}

func (s *sessionCenterPane) drawDashboardHelp(view grid.View) {
	width, height := view.Size()
	margin := textMargin(width)
	view = view.Sub(grid.Area(margin, height-1, width-2*margin, 1))
	d := s.dashboard
	var hints []keyHint
	hint := func(action keymap.Action, label string) {
		hints = append(hints, keyHint{key: firstKey(d.keys, action), label: label})
	}
	if d.editor.Element().FocusedWithin() {
		token, open := d.editor.popup.Token()
		switch {
		case !open:
			if !d.editor.Controller().Empty() {
				hint(sendPrompt, "send")
				hint(agentOpenAfterSend, "send & open")
			} else if d.target.workspace == "" {
				hint(sendPrompt, "open")
			}
			hint(agentSwitch, "list")
			if s.canChooseWorktree() {
				hint(agentWorktree, "worktree")
			}
			hint(agentBack, "back")
		case token.Trigger.Prefix == fileCompletionPrefix:
			hint(sendPrompt, "insert path")
			hint(agentAttach, "attach local file")
			hint(agentBack, "dismiss")
		case d.completion.runsSelection():
			hint(sendPrompt, "run command")
			hint(agentBack, "dismiss")
		default:
			hint(sendPrompt, "add arguments")
			hint(agentBack, "dismiss")
		}
		drawKeyHints(view, s.theme, hints, keyHint{})
		return
	}
	if d.help {
		hint(agentBack, "back")
		drawKeyHints(view, s.theme, hints, keyHint{key: "?", label: "hide help"})
		return
	}
	if key := s.picker.List().Bindings().Keys(base.Activate); len(key) > 0 {
		hints = append(hints, keyHint{key: key[0].String(), label: "open"})
	}
	if selected, ok := s.picker.List().Current(); ok && selected.Status == protocol.SessionStatusWaiting {
		hint(agentSwitch, "review")
	} else {
		hint(agentSwitch, "reply")
	}
	hint(newSession, "new")
	if d.activeRunID != "" {
		hint(agentStop, "stop")
	}
	if s.catalog.traversal.Cursor() != "" {
		hint(agentMore, "more")
	}
	hint(agentBack, "back")
	drawKeyHints(view, s.theme, hints, keyHint{key: "?", label: "shortcuts"})
}

func (s *sessionCenterPane) drawDashboardGuide(view grid.View) {
	var rows []keyHint
	column := 0
	pair := func(key, label string) {
		if key != "" {
			rows = append(rows, keyHint{key: key, label: label})
			column = max(column, text.Width(key)+2*columnGap)
		}
	}
	add := func(action keymap.Action, label string) { pair(firstKey(s.dashboard.keys, action), label) }
	add(newSession, "Dispatch a new agent")
	add(agentSwitch, "Reply, review or go back")
	add(sendPrompt, "Send a draft")
	add(insertNewline, "Insert a line break")
	add(agentOpenAfterSend, "Send and open the agent")
	pair("@", "Reference a workspace file")
	add(agentAttach, "Attach a local file")
	add(commandPalette, "Search commands")
	add(voiceInput, "Dictate at the caret")
	add(agentWorkspace, "Choose workspace")
	if s.dashboard.chooseWorktree != nil {
		add(agentWorktree, "Choose a Git worktree")
	}
	if s.dashboard.vim {
		pair("j/k", "Move through the list")
	}
	add(searchTranscript, "Filter agents")
	add(agentGroup, "Group agents")
	add(agentFavorite, "Toggle favorite")
	add(agentRename, "Rename agent")
	add(agentStop, "Stop or delete")
	add(agentPending, "Pending new agents")
	add(agentMore, "Load more sessions")
	view.Text(0, 0, "Agent shortcuts", s.theme.Strong)
	w, h := view.Size()
	view = view.Sub(grid.Area(0, 1, w, h-1))
	h--
	lines := len(rows)
	if h < lines && w >= 60 {
		lines = (lines + 1) / 2
		w /= 2
	}
	for i, row := range rows {
		if y := i % lines; y < h {
			x := i / lines * w
			view.Text(x, y, row.key, s.theme.Muted)
			text.Of(row.label, s.theme.Text).Truncate(w-column-columnGap, s.theme.Glyphs.Ellipsis).Draw(view, x+column, y)
		}
	}
}

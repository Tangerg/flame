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
		d.drafts[d.target] = d.editor.capture()
	}
}

func (d *agentDashboard) replaceDraft(message authoring.Message) {
	d.editor.clear()
	d.editor.insertMessage(message)
	d.editor.Controller().SelectNone()
}

func (d *agentDashboard) selectTarget(target agentTarget) {
	if target == d.target {
		return
	}
	d.saveDraft()
	d.target = target
	d.editor.restore(d.drafts[target])
	delete(d.drafts, target)
	d.completion.dismiss()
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

func (d *agentDashboard) dispatchIn(workspace string) {
	d.workspace = workspace
	d.help = false
	d.selectTarget(agentTarget{workspace: workspace})
	_ = d.editor.Element().RequestFocusFirst()
}

func (s *sessionCenterPane) focusOverview() {
	d := s.dashboard
	d.completion.dismiss()
	d.selectTarget(agentTarget{sessionID: d.previewID})
	_ = s.picker.query.Element().RequestFocusFirst()
}

func (s *sessionCenterPane) searchAgents(active bool) {
	s.dashboard.searching = active
	query := s.picker.query.Controller()
	if active {
		query.SetPlaceholder("s:state   a:name   or search")
	} else {
		query.Clear()
		query.SetPlaceholder("search loaded sessions")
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
	return s.picker.query.Controller().Empty()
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
		session, ok := s.picker.Current()
		if !ok || session.ID != target.sessionID {
			d.notice("select an agent to reply")
			return
		}
		if message.IsEmpty() {
			s.picker.items.Do(base.Activate)
			return
		}
		if !command && session.Status == protocol.SessionStatusWaiting {
			d.notice("return to the list and press Tab to review pending decisions")
			return
		}
	}
	if !message.HasInput() {
		return
	}
	if command {
		d.runCommand(name, argument, func() {
			d.replaceDraft(authoring.Message{Attachments: message.Attachments})
		})
		return
	}
	if err := d.send(target, message, attach); err != nil {
		d.notice(err.Error())
		return
	}
	d.editor.clear()
	delete(d.drafts, target)
}

func (s *sessionCenterPane) handleDashboardAction(action keymap.Action) bool {
	d := s.dashboard
	editing := d.editor.Element().FocusedWithin()
	switch {
	case action == showDashboard:
		s.picker.cancel()
	case action == commandPalette:
		d.runCommand("help", "", func() {})
	case action == newSession:
		d.dispatchIn(d.workspace)
	case action == searchTranscript:
		s.focusOverview()
		s.searchAgents(editing || !d.searching && s.picker.query.Controller().Empty())
	case editing && action == voiceInput:
		d.runCommand("voice", "", func() {})
	case editing && action == insertNewline:
		d.editor.Controller().Insert("\n")
	case editing && action == sendPrompt:
		if !d.completion.handleSend() {
			s.submitAgentInput(false)
		}
	default:
		return false
	}
	return true
}

func (s *sessionCenterPane) handleDashboardKey(key input.Key) bool {
	d := s.dashboard
	editing := d.editor.Element().FocusedWithin()
	sendAndOpen := key.Mods == input.Ctrl && key.Rune == 's'
	if editing && (sendAndOpen && d.completion.handleSend() || d.completion.handleCompletion(key)) {
		return true
	}
	switch {
	case editing && key.Mods == input.Ctrl && key.Rune == 'o':
		d.runCommand("attach", "", func() {})
	case key.Is(input.Tab, 0):
		selected, ok := s.picker.Current()
		if editing {
			s.focusOverview()
		} else if !ok {
			d.dispatchIn(d.workspace)
		} else if selected.Status == protocol.SessionStatusWaiting {
			d.review()
		} else {
			d.help = false
			d.selectTarget(agentTarget{sessionID: d.previewID})
			_ = d.editor.Element().RequestFocusFirst()
		}
	case key.Is(input.Esc, 0):
		switch {
		case d.help:
			d.help = false
			s.Element().Invalidate()
		case editing:
			s.focusOverview()
		case d.searching || !s.picker.query.Controller().Empty():
			s.searchAgents(false)
		default:
			s.picker.cancel()
		}
	case key.Mods == input.Ctrl && (key.Rune == '/' || !editing && key.Rune == '_'):
		return s.handleDashboardAction(searchTranscript)
	case key.Mods == input.Ctrl && key.Rune == 'l':
		d.chooseWorkspace()
	case key.Mods == input.Ctrl && key.Rune == 'w' && s.canChooseWorktree():
		d.chooseWorktree()
	case sendAndOpen:
		s.submitAgentInput(true)
	case editing && d.editor.Controller().Empty() && (key.Is(input.Up, 0) || key.Is(input.Down, 0)):
		d.selectTarget(agentTarget{sessionID: d.previewID})
		s.picker.handleKey(key)
	case editing && (d.target.workspace != "" || key.Rune == 'y'):
		return false
	case key.Mods == input.Ctrl:
		session, selected := s.picker.Current()
		switch key.Rune {
		case 'g':
			s.toggleGrouping()
		case 'x':
			if selected && session.Status == protocol.SessionStatusRunning && d.activeRunID != "" {
				d.stopRun(session, d.activeRunID)
			} else if selected && session.Status == protocol.SessionStatusIdle {
				s.delete(session)
			}
		case 't':
			if selected {
				s.toggleFavorite(session)
			}
		case 'r':
			if selected {
				s.rename(session)
			}
		case 'y':
			d.reviewOpenings()
		default:
			return false
		}
	case !editing && key.Rune == '?' && s.picker.query.Controller().Empty():
		d.help = !d.help
		s.Element().Invalidate()
	case !editing && !d.vim && !d.searching && key.Mods == 0 && key.Rune == '/' && s.picker.query.Controller().Empty():
		if d.target == (agentTarget{}) {
			d.dispatchIn(d.workspace)
		}
		if !d.editor.Controller().Empty() {
			d.runCommand("help", "", func() {})
			break
		}
		d.help = false
		_ = d.editor.Element().RequestFocusFirst()
		d.editor.Controller().Insert(commandPrefix)
	case !editing && d.vim && !d.searching && s.picker.query.Controller().Empty() && key.Mods == 0:
		switch key.Rune {
		case 'j', 'k':
			move := input.Key{Code: input.Down}
			if key.Rune == 'k' {
				move.Code = input.Up
			}
			s.picker.handleKey(move)
		case 'i':
			if len(d.waiting) != 0 {
				d.review()
			} else {
				_ = d.editor.Element().RequestFocusFirst()
			}
		case '/':
			s.searchAgents(true)
		default:
			return false
		}
	default:
		return false
	}
	return true
}

func (s *sessionCenterPane) toggleGrouping() {
	s.dashboard.byWorkspace = !s.dashboard.byWorkspace
	s.SetCatalog(s.catalog)
}

func (s *sessionCenterPane) agentInput() scene.Element {
	d := s.dashboard
	box := kit.Box{Theme: s.theme, Glyphs: s.glyphs, Padding: layout.Symmetric(0, 1), FooterAlign: layout.End}
	group := scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: d.editor.Element()}},
		Layout: func(size image.Point, _ []scene.Item) []image.Rectangle {
			if size.Y < 3 {
				return []image.Rectangle{{Max: size}}
			}
			return []image.Rectangle{box.InnerRect(size)}
		},
		Element: scene.ElementConfig{Paint: func(frame scene.Frame) {
			if _, h := frame.Size(); h < 3 {
				return
			}
			panel := box
			if d.editor.Element().FocusedWithin() {
				panel.Theme.Border = s.theme.Accent
			}
			if d.target.workspace != "" {
				panel.Title = "+ New Agent · " + statusLineText(d.target.workspace)
				panel.Footer = d.model
			} else if session, ok := s.picker.Current(); ok {
				label := "Reply"
				if session.Status == protocol.SessionStatusRunning {
					label = "Queue reply"
				}
				title := d.title(session)
				panel.Title = label + " · " + title
				if title != shortIdentity(session.ID) {
					panel.Title += " · " + shortIdentity(session.ID)
				}
				if session.Status == protocol.SessionStatusWaiting {
					panel.Title = "Decision pending · tab review · enter open"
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
	d := s.dashboard
	width, height := view.Size()
	if height == 0 {
		return
	}
	line := "ctrl+g group   ctrl+l workspace"
	hint := firstKey(d.keys, newSession) + " new   tab reply   enter open"
	if d.editor.Element().FocusedWithin() {
		send := firstKey(d.keys, sendPrompt)
		hint = send + " send   ctrl+s send & open   tab list   esc back"
		line = "@ file   / commands   ctrl+o attach   " + firstKey(d.keys, voiceInput) + " voice   " + firstKey(d.keys, insertNewline) + " newline"
		if token, open := d.completion.popup.Token(); open {
			line = "up/down choose   tab complete   esc dismiss"
			switch {
			case token.Trigger.Prefix == fileCompletionPrefix:
				hint = send + " insert path   ctrl+o attach local file"
			case d.completion.readyToRun():
				hint = send + " run command"
			default:
				hint = send + " complete command"
			}
		}
	} else {
		if len(d.waiting) > 0 {
			hint = firstKey(d.keys, newSession) + " new   tab review   enter open"
		} else if d.activeRunID != "" {
			hint += "   ctrl+x stop"
		}
		const movement, help, back = "   j/k move   / search", "   ? help", "   esc back"
		if d.vim && text.Width(hint+movement+help+back) <= width {
			hint += movement
		}
		hint += help
		if text.Width(hint+back) <= width {
			hint += back
		}
	}
	if s.canChooseWorktree() {
		line += "   ctrl+w worktree"
	}
	if s.catalog.traversal.Cursor() != "" {
		line = "alt+l more   " + line
	}
	if !d.editor.Element().FocusedWithin() {
		for _, action := range []string{"   " + firstKey(d.keys, commandPalette) + " commands", "   ctrl+t favorite", "   ctrl+r rename"} {
			if text.Width(line+action) <= width {
				line += action
			}
		}
	}
	if height >= 2 {
		text.Of(line, s.theme.Context).Truncate(width, s.glyphs.Ellipsis).Draw(view, 0, 0)
	}
	text.Of(hint, s.theme.Subtle).Truncate(width, s.glyphs.Ellipsis).Draw(view, 0, height-1)
}

func (s *sessionCenterPane) drawDashboardGuide(view grid.View) {
	rows := []string{
		"Agent shortcuts · ? close",
		firstKey(s.dashboard.keys, newSession) + "   Dispatch a new agent",
		"tab      Reply, review or go back",
		"enter    Send or open the agent",
		"ctrl+s   Send and open the agent",
		"@        Reference a workspace file",
		"ctrl+o   Attach a local file",
		firstKey(s.dashboard.keys, commandPalette) + "   Search commands",
		firstKey(s.dashboard.keys, voiceInput) + "       Dictate at the caret",
		"ctrl+l   Choose workspace",
	}
	if s.dashboard.chooseWorktree != nil {
		rows = append(rows, "ctrl+w   Choose a Git worktree")
	}
	rows = append(rows,
		firstKey(s.dashboard.keys, searchTranscript)+"   Filter s:state a:name",
		"ctrl+g   Group agents",
		"ctrl+t   Toggle favorite",
		"ctrl+r   Rename agent",
		"ctrl+x   Stop or delete",
		"ctrl+y   Pending new agents",
		"alt+l    Load more sessions",
	)
	w, h := view.Size()
	lines := len(rows)
	if h < lines && w >= 60 {
		lines = (lines + 1) / 2
		w /= 2
	}
	for i, row := range rows {
		if i%lines >= h {
			continue
		}
		style := s.theme.Text
		if i == 0 {
			style = s.theme.Accent
		}
		text.Of(row, style).Truncate(w-1, s.glyphs.Ellipsis).Draw(view, i/lines*w, i%lines)
	}
}

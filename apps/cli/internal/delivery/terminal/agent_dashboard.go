package terminal

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type agentDashboard struct {
	currentID   string
	keys        *keymap.Map
	vim         bool
	searching   bool
	byWorkspace bool
	newSession  func()
	stopRun     func(string)
	previewID   string
	activeRunID string
	preview     []text.Line
}

func (a *app) showDashboard() {
	a.sessions.showCatalog(&agentDashboard{
		currentID: a.lifecycle.state.current.ID, keys: a.keys.application, vim: a.settings.UI.VimMode,
		newSession: func() {
			a.confirm.ask("New session", "Start a new session in this workspace?", "Start", "", func() {
				a.sessions.dismissCatalog()
				a.lifecycle.NewSession()
			})
		},
		stopRun: func(id string) {
			active := func() bool {
				return a.runs.conversation().RunID() == id &&
					a.runs.conversation().Phase() == conversation.Running && !a.runs.cancelPending()
			}
			if active() {
				a.confirm.askWhile("Stop run", "Stop the current run in "+displayTitle(a.lifecycle.state.current)+"?", "Stop run", "", active, func() {
					a.sessions.dismissCatalog()
					a.runs.cancel()
				})
			}
		},
	})
}

func (b *sessionBrowser) dashboardOpen() bool {
	return b.dialog.Open() && b.pane.dashboard != nil
}

func (b *sessionBrowser) previewSelected() {
	if b.dashboardOpen() {
		session, _ := b.pane.picker.Current()
		if session.ID != b.pane.dashboard.previewID {
			b.refreshPreview()
		}
	}
}

func (b *sessionBrowser) refreshPreview() {
	d := b.pane.dashboard
	selected, ok := b.pane.picker.Current()
	if d.previewID != selected.ID {
		d.previewID, d.preview = selected.ID, nil
		d.activeRunID = ""
	}
	if !ok {
		b.tasks.operations.Cancel(sessionPreviewOperation)
		return
	}
	b.tasks.application(sessionPreviewOperation, func(ctx context.Context) (conversation.SessionSnapshot, error) {
		return b.runtime.GetSession(ctx, selected.ID)
	}, func(snapshot conversation.SessionSnapshot, err error) {
		d.activeRunID = ""
		if err != nil {
			d.preview = []text.Line{text.Of("Preview unavailable · "+statusLineText(err.Error()), b.theme.Warning)}
		} else {
			if run, ok := snapshot.ActiveRun(); ok && run.Status == protocol.RunStatusRunning && selected.ID == d.currentID {
				d.activeRunID = run.ID
			}
			d.preview = agentPreview(snapshot, b.theme)
		}
		b.pane.Element().Invalidate()
	})
}

func dashboardPriority(status protocol.SessionStatus) int {
	switch status {
	case protocol.SessionStatusWaiting:
		return 0
	case protocol.SessionStatusRunning:
		return 1
	default:
		return 2
	}
}

func (d *agentDashboard) sorted(items []conversation.Session) []conversation.Session {
	rows := slices.Clone(items)
	slices.SortStableFunc(rows, func(a, b conversation.Session) int {
		if d.byWorkspace && a.Workspace.Path != b.Workspace.Path {
			return strings.Compare(a.Workspace.Path, b.Workspace.Path)
		}
		if a.Status != b.Status {
			return cmp.Compare(dashboardPriority(a.Status), dashboardPriority(b.Status))
		}
		if a.Favorite != b.Favorite {
			if a.Favorite {
				return -1
			}
			return 1
		}
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})
	return rows
}

func (d *agentDashboard) label(session conversation.Session, glyphs kit.Glyphs) string {
	prefix := string(session.Status)
	if session.ID == d.currentID {
		prefix += " · here"
	}
	if session.Favorite {
		prefix = glyphs.Taken + " " + prefix
	}
	if d.byWorkspace {
		prefix = filepath.Base(displayWorkspace(session.Workspace)) + format.Separator + prefix
	}
	return prefix + format.Separator + displayTitle(session)
}

func (s *sessionCenterPane) handleDashboardKey(key input.Key) bool {
	d := s.dashboard
	if action, _ := d.keys.ActionFor(key); action == showDashboard {
		s.picker.cancel()
		return true
	} else if action == newSession {
		d.newSession()
		return true
	}
	if key.Is(input.Esc, 0) && (d.searching || !s.picker.query.Controller().Empty()) {
		d.searching = false
		s.picker.query.Controller().Clear()
		s.picker.query.Controller().SetPlaceholder("search loaded sessions")
		return true
	}
	if d.vim && !d.searching && s.picker.query.Controller().Empty() && key.Mods == 0 {
		switch key.Rune {
		case 'j', 'k':
			move := input.Key{Code: input.Down}
			if key.Rune == 'k' {
				move.Code = input.Up
			}
			s.picker.handleKey(move, move)
			return true
		case '/':
			d.searching = true
			s.picker.query.Controller().SetPlaceholder("type to filter")
			return true
		}
	}
	if key.Mods != input.Ctrl {
		return false
	}
	s.picker.cancelPress()
	session, selected := s.picker.Current()
	switch key.Rune {
	case 'g':
		d.byWorkspace = !d.byWorkspace
		s.SetCatalog(s.catalog)
		s.picker.notifySelection()
	case 'x':
		if selected && d.activeRunID != "" && session.ID == d.currentID {
			d.stopRun(d.activeRunID)
		}
	case 't':
		if selected {
			s.toggleFavorite(session)
		}
	case 'r':
		if selected {
			s.rename(session)
		}
	default:
		return false
	}
	return true
}

func (s *sessionCenterPane) drawDashboardHeader(view grid.View) {
	counts := make(map[protocol.SessionStatus]int)
	for _, session := range s.catalog.items {
		counts[session.Status]++
	}
	group := "By status"
	if s.dashboard.byWorkspace {
		group = "By workspace"
	}
	if s.catalog.traversal.Cursor() != "" {
		group += " · loaded only"
	}
	x := view.Text(0, 0, fmt.Sprintf("%d waiting", counts[protocol.SessionStatusWaiting]), s.theme.Warning)
	x += view.Text(x, 0, fmt.Sprintf("   %d running", counts[protocol.SessionStatusRunning]), s.theme.Accent)
	x += view.Text(x, 0, fmt.Sprintf("   %d idle", counts[protocol.SessionStatusIdle]), s.theme.Text)
	view.Text(x, 0, "     "+group, s.theme.Subtle)
}

func (s *sessionCenterPane) drawDashboardHelp(view grid.View) {
	d := s.dashboard
	width, height := view.Size()
	hint := "enter open   esc back"
	if d.searching || !s.picker.query.Controller().Empty() {
		hint = "enter open   esc clear search"
	} else if d.vim {
		hint += "   j/k move   / search"
	} else {
		hint += "   up/down move"
	}
	if d.activeRunID != "" {
		hint += "   ctrl+x stop"
	}
	text.Of(hint, s.theme.Subtle).Truncate(width, s.glyphs.Ellipsis).Draw(view, 0, height-1)
	if height < 2 {
		return
	}
	line := "ctrl+g group   ctrl+t favorite   ctrl+r rename"
	if key := firstKey(d.keys, newSession); key != "" {
		line += "   " + key + " new"
	}
	if s.catalog.traversal.Cursor() != "" {
		line = "alt+l load more   " + line
	}
	text.Of(line, s.theme.Context).Truncate(width, s.glyphs.Ellipsis).Draw(view, 0, 0)
}

func (s *sessionCenterPane) drawAgentPreview(view grid.View, session conversation.Session) {
	w, h := view.Size()
	title := displayTitle(session)
	if s.dashboard.currentID == session.ID {
		title += " · current session"
	}
	rows := []text.Line{
		text.Of(title, s.theme.Strong),
		text.Of(displayWorkspace(session.Workspace), s.theme.Context),
		text.Of(joinStatusLabels(session.Model, string(session.Status), shortIdentity(session.ID)), s.theme.Subtle),
	}
	if s.dashboard.preview == nil {
		rows = append(rows, text.Of("Loading activity…", s.theme.Muted))
	} else {
		rows = append(rows, s.dashboard.preview...)
	}
	for i, row := range rows {
		if i >= h {
			break
		}
		if i == len(rows)-1 && i >= 3 {
			for offset, wrapped := range row.Truncate((h-i)*w, s.glyphs.Ellipsis).Wrap(w) {
				wrapped.Draw(view, 0, i+offset)
			}
		} else {
			row.Truncate(w, s.glyphs.Ellipsis).Draw(view, 0, i)
		}
	}
}

func agentPreview(snapshot conversation.SessionSnapshot, theme kit.Theme) []text.Line {
	var rows []text.Line
	add := func(value string, style grid.Style) {
		rows = append(rows, text.Of(statusLineText(value), style))
	}
	for _, interrupt := range snapshot.Interrupts {
		switch item := interrupt.(type) {
		case conversation.Question:
			add("Question · "+item.Title, theme.Warning)
		case conversation.Approval:
			add("Approval · "+item.Title, theme.Warning)
		}
	}
	if goal := snapshot.Goal; goal != nil {
		add("Goal · "+string(goal.Status)+" · "+goal.Objective, theme.Accent)
	}
	latest, ok := snapshot.LatestRun()
	if !ok {
		add("No runs yet", theme.Muted)
		return rows
	}
	var children, active int
	for _, run := range snapshot.Runs {
		if !run.Lineage.IsRoot() && run.Lineage.RootRunID() == latest.ID {
			children++
			if run.Status != protocol.RunStatusFinished {
				active++
			}
		}
	}
	stats := joinStatusLabels(string(latest.Outcome.Status), countedNoun(latest.Usage.Steps, "step"), headerUsageLabel(latest.Usage))
	if children > 0 {
		stats += fmt.Sprintf(" · %d/%d subagents active", active, children)
	}
	add(stats, theme.Muted)
	var prompt, activity string
	for _, block := range slices.Backward(snapshot.Transcript) {
		if block.RunID != latest.ID || block.Redacted {
			continue
		}
		if block.Kind == conversation.BlockUser {
			prompt = block.Text
			break
		}
		if activity != "" {
			continue
		}
		switch block.Kind {
		case conversation.BlockAssistant, conversation.BlockError, conversation.BlockNotice:
			activity = block.Text
		case conversation.BlockTool:
			if tool := block.Tool; tool != nil {
				activity = cmp.Or(tool.Summary, tool.Name)
			}
		}
	}
	if prompt != "" {
		add("You · "+prompt, theme.Context)
	}
	if activity != "" {
		add("Flame · "+activity, theme.Text)
	}
	return rows
}

package terminal

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const sidebarMinWidth = 120

type sidebarFrame struct {
	session *sessionContextLease
	actions []func()
}

func (a *app) turnSidebar() scene.Element {
	var shown scene.Snapshot[sidebarFrame]
	return scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) {
			shown.Stage(frame, sidebarFrame{a.lifecycle.state.context, a.drawSidebar(frame.View)})
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			panel, ok := event.Read(&shown)
			if !ok || !a.lifecycle.state.context.current(panel.session) {
				return event.Result(true)
			}
			if y := mouse.Pos.Y; y >= 0 && y < len(panel.actions) && mouse.Pos.X >= 2 && panel.actions[y] != nil {
				panel.actions[y]()
			}
			return event.Result(true)
		},
	})
}

func (a *app) drawSidebar(view grid.View) []func() {
	w, h := view.Size()
	if w < 3 || h < 3 {
		return nil
	}
	t := a.transcript
	theme, glyphs := t.theme, t.glyphs
	for y := range h {
		view.Text(0, y, glyphs.Vertical.String(), theme.Divider)
	}
	w -= 2
	view = view.Sub(grid.Area(2, 0, w, h))
	rows := make([]func(), h)
	end := h
	hint := func(action keymap.Action, label string) {
		end--
		keys := firstKey(a.keys.application, action)
		kit.Split{Start: text.Of(label, theme.Muted), End: text.Of(keys, theme.Accent)}.Draw(view.Sub(grid.Area(0, end, w, 1)))
		rows[end] = func() { a.handleConfiguredAction(action) }
	}
	if a.prompts.parked() == nil && h >= 6 {
		hint(showTimeline, "Full timeline")
	}
	if !t.scroll.FollowingEnd() && h >= 7 {
		hint(scrollBottom, "Jump to latest")
	}
	y := 0
	if n := min(a.activity.HeightForWidth(w), end-3); n >= 2 {
		a.activity.Draw(view.Sub(grid.Area(0, 0, w, n)))
		for i := range n {
			rows[i] = a.showPlan
		}
		y = n + 1
	}
	if a.prompts.parked() == nil && len(a.header.changes) > 0 && end-y >= 7 {
		count := min(len(a.header.changes), (end-y)/3)
		end -= count + 1
		a.drawChangedFiles(view.Sub(grid.Area(0, end, w, count+1)), rows[end:end+count+1])
		end--
	}
	turns := t.turns()
	heading := fmt.Sprintf("Recent turns  %d", len(turns))
	kit.Split{Start: text.Of(heading, theme.Heading), End: text.Of(firstKey(a.keys.application, jumpTurn)+" find", theme.Accent)}.Draw(view.Sub(grid.Area(0, y, w, 1)))
	rows[y] = func() { a.handleConfiguredAction(jumpTurn) }
	y++
	selected := t.selectedID()
	if selected == 0 && !t.scroll.FollowingEnd() {
		selected, _ = t.content.Visible()
	}
	current := len(turns) - 1
	if selected != 0 {
		index := t.content.BlockIndex(selected)
		for current >= 0 && t.content.BlockIndex(turns[current].id) > index {
			current--
		}
	}
	start, stop := centeredWindow(len(turns), end-y, current)
	for i := start; i < stop; i++ {
		turn := turns[i]
		line, _, _ := strings.Cut(strings.TrimSpace(turn.source), "\n")
		prefix, style := "  ", theme.Muted
		if i == current {
			prefix, style = glyphs.Marker+" ", theme.Accent
		}
		text.Of(prefix+statusLineText(line), style).Truncate(w, glyphs.Ellipsis).Draw(view, 0, y)
		origin := turn.origin
		rows[y] = func() { a.goToTurn(origin) }
		y++
	}
	return rows
}

func (a *app) drawChangedFiles(view grid.View, rows []func()) {
	w, _ := view.Size()
	theme, glyphs := a.appearance.theme, a.appearance.glyphs
	changes := a.header.changes
	root := a.lifecycle.state.current.Workspace.Path
	title := fmt.Sprintf("Changes  %d", len(changes))
	kit.Split{Start: text.Of(title, theme.Heading), End: text.Of("/changes", theme.Accent)}.Draw(view.Sub(grid.Area(0, 0, w, 1)))
	rows[0] = func() {
		if a.prompts.parked() == nil {
			a.screens.inspection.ShowWorkspaceChanges(root)
		}
	}
	for i, change := range changes[:len(rows)-1] {
		stat := change.Stat()
		if stat == "" {
			stat = string(change.Status)
		}
		kit.Split{
			Start: text.Of(statusLineText(change.Path), theme.Text), End: text.Of(stat, theme.Muted),
			Gap: 1, Ellipsis: glyphs.Ellipsis,
		}.Draw(view.Sub(grid.Area(0, i+1, w, 1)))
		rows[i+1] = func() {
			if a.prompts.parked() == nil {
				a.screens.inspection.showDiff(workspace.DiffRequest{
					Workspace: root, Path: change.Path, Mode: protocol.DiffModeWorktree, Format: protocol.DiffFormatRows,
				})
			}
		}
	}
}

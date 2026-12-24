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

type sidebarFrame struct {
	session *sessionContextLease
	rows    []sidebarTarget
}

// sidebarTarget is where a row leads. Only one of the fields is set.
type sidebarTarget struct {
	action  keymap.Action
	turn    entryOrigin
	changes bool
	file    string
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
			type sessionTarget struct {
				session *sessionContextLease
				sidebarTarget
			}
			target, _ := event.Read(&shown, func(panel sidebarFrame) sessionTarget {
				target := sessionTarget{session: panel.session}
				if y := mouse.Pos.Y; y >= 0 && y < len(panel.rows) && mouse.Pos.X >= 2 {
					target.sidebarTarget = panel.rows[y]
				}
				return target
			})
			if a.lifecycle.state.context.current(target.session) {
				a.openSidebarTarget(target.sidebarTarget)
			}
			return event.Result(true)
		},
	})
}

func (a *app) openSidebarTarget(target sidebarTarget) {
	switch {
	case target.action != "":
		a.handleConfiguredAction(target.action)
	case target.turn != (entryOrigin{}):
		a.goToTurn(target.turn)
	case target.changes:
		a.showWorkspaceChanges()
	case target.file != "" && !a.prompts.parked():
		a.screens.inspection.showDiff(workspace.DiffRequest{
			Workspace: a.lifecycle.state.current.Workspace.Path, Path: target.file,
			Mode: protocol.CompareAll, Format: protocol.DiffFormatRows,
		}, nil)
	}
}

func (a *app) drawSidebar(view grid.View) []sidebarTarget {
	w, h := view.Size()
	if w < 3 || h < 3 {
		return nil
	}
	t := a.transcript
	theme := t.theme
	for y := range h {
		view.Text(0, y, theme.Glyphs.Vertical.String(), theme.Divider)
	}
	w -= 2
	view = view.Sub(grid.Area(2, 0, w, h))
	rows := make([]sidebarTarget, h)
	end := h
	hint := func(action keymap.Action, label string) {
		end--
		keys := firstKey(a.keys.application, action)
		kit.Split{Start: text.Of(label, theme.Muted), End: text.Of(keys, theme.Subtle)}.Draw(view.Sub(grid.Area(0, end, w, 1)))
		rows[end] = sidebarTarget{action: action}
	}
	if !a.prompts.parked() && h >= 6 {
		hint(showTimeline, "Full timeline")
	}
	y := 0
	if n := min(a.activity.HeightForWidth(w), end-3); n >= 2 {
		a.activity.Draw(view.Sub(grid.Area(0, 0, w, n)))
		for i := range n {
			rows[i] = sidebarTarget{action: showPlan}
		}
		y = n + 1
	}
	if !a.prompts.parked() && len(a.header.changes) > 0 && end-y >= 7 {
		count := min(len(a.header.changes), (end-y)/3)
		end -= count + 1
		a.drawChangedFiles(view.Sub(grid.Area(0, end, w, count+1)), rows[end:end+count+1])
		end--
	}
	turns := t.turns()
	heading := fmt.Sprintf("Recent turns  %d", len(turns))
	kit.Split{Start: text.Of(heading, theme.Heading), End: text.Of(firstKey(a.keys.application, jumpTurn)+" find", theme.Muted)}.Draw(view.Sub(grid.Area(0, y, w, 1)))
	rows[y] = sidebarTarget{action: jumpTurn}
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
			prefix, style = theme.Glyphs.Marker+" ", theme.Accent
		}
		text.Of(prefix+statusLineText(line), style).Truncate(w, theme.Glyphs.Ellipsis).Draw(view, 0, y)
		rows[y] = sidebarTarget{turn: turn.origin}
		y++
	}
	return rows
}

func (a *app) showWorkspaceChanges() {
	if !a.prompts.parked() {
		a.screens.inspection.ShowWorkspaceChanges(a.lifecycle.state.current.Workspace.Path)
	}
}

func (a *app) drawChangedFiles(view grid.View, rows []sidebarTarget) {
	w, _ := view.Size()
	theme := a.appearance.theme
	files := a.header.changes
	title := fmt.Sprintf("Changes  %d", len(files))
	kit.Split{Start: text.Of(title, theme.Heading), End: text.Of("/changes", theme.Accent)}.Draw(view.Sub(grid.Area(0, 0, w, 1)))
	rows[0] = sidebarTarget{changes: true}
	for i, file := range files[:len(rows)-1] {
		extent := changeColumns(theme, files[i:i+1], files)
		if added, removed := changedLines(files[i : i+1]); added+removed == 0 {
			extent = text.Of(changeNote(file.Change), theme.Muted)
		}
		kit.Split{
			Start: text.Of(statusLineText(file.Path), theme.Text), End: extent,
			Gap: 1, Ellipsis: theme.Glyphs.Ellipsis,
		}.Draw(view.Sub(grid.Area(0, i+1, w, 1)))
		rows[i+1] = sidebarTarget{file: file.Path}
	}
}

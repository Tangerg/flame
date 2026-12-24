package terminal

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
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

const (
	shellPickerTitle                  = "Session shells"
	toggleRunningShells keymap.Action = "toggle running shells"
)

type shellCatalog struct {
	*pickerDialog[protocol.Shell]
	keys        keymap.Map
	confirm     func(keymap.Action)
	shells      []protocol.Shell
	runningOnly bool
}

func (a *app) newShellPicker() *shellCatalog {
	theme := a.appearance.theme
	d := &shellCatalog{confirm: a.confirmShell}
	d.keys.Bind(toggleRunningShells, input.Ctrl.Rune('r'))
	d.keys.Bind(stopShell, input.Alt.Rune('s'))
	d.keys.Bind(releaseShell, input.Alt.Rune('d'))
	for _, binding := range d.keys.Bindings() {
		d.keys.SetPressOnly(binding.Action, true)
	}
	d.pickerDialog = newPickerDialog(pickerDialogConfig[protocol.Shell]{
		stack: a.stack, theme: theme,
		footer: d.footer(theme),
		title:  shellPickerTitle, search: "search titles or shell IDs", where: layout.Placement{Width: standardDialogWidth, Height: 14},
		label: func(sh protocol.Shell) string {
			return shellStatus(sh.State, sh.ExitCode, sh.Signal) + format.Separator + statusLineText(sh.Title)
		},
		detail: func(sh protocol.Shell) string { return sh.ID },
		key:    func(sh protocol.Shell) string { return sh.ID },
		keys:   &d.keys,
		do: func(action keymap.Action) bool {
			d.do(action)
			return true
		},
		preview: func(sh protocol.Shell, width int) kit.Stack {
			status := shellStatus(sh.State, sh.ExitCode, sh.Signal)
			lines := []text.Line{text.Of(status+format.Separator+sh.ID, theme.Muted), text.Of(sh.RunID, theme.Text).Truncate(width, theme.Glyphs.Ellipsis)}
			command := text.Of(statusLineText(sh.Title), theme.Strong)
			return previewLines(append(lines, command.Preview(width-previewInset(theme.Glyphs), 2, theme.Glyphs.Ellipsis)...), theme.Glyphs)
		},
		choose: a.openShell,
	})
	d.picker.indicator = func(sh protocol.Shell) text.Line {
		style := theme.Success
		switch {
		case sh.EndedAt == nil:
			style = theme.Info
		case sh.Signal != "":
			style = theme.Warning
		case sh.State == protocol.ShellLost || sh.ExitCode != nil && *sh.ExitCode != 0:
			style = theme.Danger
		}
		return text.Of(theme.Glyphs.Taken+" ", style)
	}
	return d
}

func (a *app) showShells() {
	if a.lifecycle.state.current.ID == "" {
		a.message("no session shells yet")
		return
	}
	d := a.shellPicker
	d.runningOnly = false
	d.picker.Reset()
	a.reopenShells()
}

func (a *app) reopenShells() {
	d := a.shellPicker
	d.dialog.SetDescription("")
	d.dialog.Show()
	// Replacing a displayed picker invalidates its pending activation.
	// The status bar already follows this catalog while the picker is closed.
	if len(d.shells) == 0 {
		d.dialog.SetTitle(shellPickerTitle)
		d.picker.List().SetItems(nil)
		a.refreshShells()
		return
	}
	d.display()
}

func (d *shellCatalog) running() int {
	running := 0
	for running < len(d.shells) && d.shells[running].EndedAt == nil {
		running++
	}
	return running
}

func (d *shellCatalog) display() {
	running := d.running()
	d.dialog.SetTitle(fmt.Sprintf("%s · %d running · %d done", shellPickerTitle, running, len(d.shells)-running))
	items := d.shells
	if d.runningOnly {
		items = items[:running]
	}
	d.picker.List().SetItems(items)
}

func (a *app) refreshShells() {
	sessionID := a.lifecycle.state.current.ID
	if sessionID == "" {
		return
	}
	d := a.shellPicker
	a.tasks.application(shellCatalogOperation, func(ctx context.Context) ([]protocol.Shell, error) {
		return a.runtime.ListSessionShells(ctx, sessionID)
	}, func(shells []protocol.Shell, err error) {
		if a.lifecycle.state.current.ID != sessionID {
			return
		}
		defer a.confirm.withdrawUnavailable()
		if err != nil {
			d.shells = nil
			if d.dialog.Open() {
				d.dialog.Dismiss()
			}
			a.message("list session shells: " + statusLineText(err.Error()))
			return
		}
		slices.SortStableFunc(shells, func(x, y protocol.Shell) int {
			if (x.EndedAt == nil) == (y.EndedAt == nil) {
				if x.EndedAt == nil {
					return 0
				}
				return y.EndedAt.Compare(*x.EndedAt)
			}
			if x.EndedAt == nil {
				return -1
			}
			return 1
		})
		d.shells = shells
		a.checkRetainedLog(shells)
		if !d.dialog.Open() {
			return
		}
		if len(shells) == 0 {
			d.dialog.Dismiss()
			a.message("no retained shells in this session")
			return
		}
		d.dialog.SetDescription("")
		d.display()
	})
}

func shellAction(sh protocol.Shell) keymap.Action {
	if sh.EndedAt == nil {
		return stopShell
	}
	return releaseShell
}

func (d *shellCatalog) do(action keymap.Action) {
	switch action {
	case toggleRunningShells:
		d.runningOnly = !d.runningOnly
		d.display()
	case base.Dismiss:
		d.dialog.Dismiss()
	case base.Activate:
		if _, ok := d.picker.List().PresentedCurrent(); ok {
			d.picker.List().Do(base.Activate)
		}
	case stopShell, releaseShell:
		d.confirm(action)
	}
}

func (d *shellCatalog) footer(theme kit.Theme) scene.Element {
	type panel struct {
		id       string
		controls []footerControl
	}
	var shown scene.Snapshot[panel]
	hints := hintTheme(theme)
	return scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) {
			width, _ := frame.Size()
			sh, selected := d.picker.List().Current()
			bar := panel{id: sh.ID}
			x := 0
			add := func(action keymap.Action, key, label string) {
				line := append(text.Of(key, hints.Accent), text.Of(" "+label, hints.Muted)...)
				if x+line.Width() > width {
					return
				}
				line.Draw(frame.View, x, 0)
				area := grid.Area(x, 0, line.Width(), 1)
				bar.controls = append(bar.controls, footerControl{action: action, area: area})
				x = area.Max.X + 2
			}
			toggle := "running only"
			if d.runningOnly {
				toggle = "show all"
			}
			if selected {
				read := "read log"
				if width < 44 {
					read = "log"
				}
				add(base.Activate, "enter", read)
				action := shellAction(sh)
				label := "stop"
				if action == releaseShell {
					label = "release"
				}
				add(action, firstKey(&d.keys, action), label)
			} else {
				message := "No matches"
				if len(d.shells) == 0 {
					message = "Reading session shells" + theme.Glyphs.Ellipsis
				} else if d.runningOnly && d.running() == 0 {
					message = "No running shells"
				}
				line := text.Of(message, theme.Subtle).Truncate(width, theme.Glyphs.Ellipsis)
				line.Draw(frame.View, 0, 0)
				x = line.Width() + 2
			}
			toggleKey := firstKey(&d.keys, toggleRunningShells)
			if x+len(toggleKey)+1+len(toggle) > width {
				toggle = "live"
				if d.runningOnly {
					toggle = "all"
				}
			}
			add(toggleRunningShells, toggleKey, toggle)
			add(base.Dismiss, "esc", "close")
			list := d.picker.List()
			count := fmt.Sprintf("%d/%d", list.Shown(), list.Len())
			if x+len(count) <= width && list.Len() > 0 {
				frame.Text(width-len(count), 0, count, theme.Subtle)
			}
			shown.Stage(frame, bar)
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			type shellTarget struct {
				id     string
				action keymap.Action
			}
			target, _ := event.Read(&shown, func(bar panel) shellTarget {
				return shellTarget{bar.id, controlAt(bar.controls, mouse.Pos)}
			})
			sh, _ := d.picker.List().Current()
			if target.action != "" && sh.ID == target.id && d.dialog.Foreground() {
				d.do(target.action)
			}
			return event.Result(true)
		},
	})
}

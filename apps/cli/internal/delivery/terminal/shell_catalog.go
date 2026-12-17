package terminal

import (
	"context"
	"fmt"
	"slices"
	"time"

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
	*pickerDialog[protocol.SessionShell]
	keys        keymap.Map
	confirm     func(keymap.Action)
	shells      []protocol.SessionShell
	runningOnly bool
	stopClock   func()
}

func (a *app) newShellPicker() *shellCatalog {
	theme, glyphs := a.appearance.theme, a.appearance.glyphs
	d := &shellCatalog{confirm: a.confirmShell}
	d.keys.Bind(toggleRunningShells, input.Ctrl.Rune('r'))
	d.keys.Bind(stopShell, input.Alt.Rune('s'))
	d.keys.Bind(releaseShell, input.Alt.Rune('d'))
	d.pickerDialog = newPickerDialog(pickerDialogConfig[protocol.SessionShell]{
		stack: &a.stack, theme: theme, glyphs: glyphs,
		footer: d.footer(theme, glyphs),
		title:  shellPickerTitle, search: "search commands or shell IDs", where: layout.Placement{Width: standardDialogWidth, Height: 14},
		label: func(sh protocol.SessionShell) string {
			return shellStatus(sh.Exit) + format.Separator + "$ " + statusLineText(sh.Command)
		},
		detail: func(sh protocol.SessionShell) string { return sh.ID },
		same:   func(left, right protocol.SessionShell) bool { return left.ID == right.ID },
		key: func(key input.Key) bool {
			action, ok := d.keys.ActionFor(key)
			if ok && key.Transition == input.Press {
				d.do(action)
			}
			return ok
		},
		preview: func(sh protocol.SessionShell, width int) []text.Line {
			duration := shellStatus(sh.Exit)
			if sh.Exit == nil && !sh.StartedAt.IsZero() {
				duration += " " + max(time.Since(sh.StartedAt), 0).Truncate(time.Second).String()
			}
			directory := text.Of(statusLineText(sh.Directory), theme.Text)
			if size := directory.Width(); size > width {
				prefix := text.Of(glyphs.Ellipsis, theme.Muted)
				from := directory.OffsetAt(size - width + prefix.Width())
				directory = append(prefix, directory.Slice(from, directory.ByteLen())...)
			}
			lines := []text.Line{text.Of(duration+format.Separator+sh.ID, theme.Muted), directory}
			command := text.Of("$ "+statusLineText(sh.Command), theme.Strong)
			return append(lines, command.Preview(width, 2, glyphs.Ellipsis)...)
		},
		choose:    a.openShell,
		dismissed: d.pauseClock,
	})
	d.picker.indicator = func(sh protocol.SessionShell) text.Line {
		style := theme.Success
		switch {
		case sh.Exit == nil:
			style = theme.Info
		case sh.Exit.Killed:
			style = theme.Warning
		case sh.Exit.Code != 0:
			style = theme.Danger
		}
		return text.Of(glyphs.Taken+" ", style)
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
		d.picker.SetItems(nil)
		a.refreshShells()
		return
	}
	a.displayShells()
}

func (d *shellCatalog) pauseClock() {
	if d.stopClock != nil {
		d.stopClock()
		d.stopClock = nil
	}
}

func (d *shellCatalog) running() int {
	running := 0
	for running < len(d.shells) && d.shells[running].Exit == nil {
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
	d.picker.SetItems(items)
}

func (a *app) displayShells() {
	d := a.shellPicker
	d.display()
	if d.running() == 0 {
		d.pauseClock()
	} else if d.stopClock == nil {
		d.stopClock = a.every(time.Second, d.dialog.Element().Invalidate)
	}
}

func (a *app) refreshShells() {
	sessionID := a.lifecycle.state.current.ID
	if sessionID == "" {
		return
	}
	d := a.shellPicker
	a.tasks.application(shellCatalogOperation, func(ctx context.Context) ([]protocol.SessionShell, error) {
		return a.runtime.ListSessionShells(ctx, sessionID)
	}, func(shells []protocol.SessionShell, err error) {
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
		slices.SortStableFunc(shells, func(x, y protocol.SessionShell) int {
			if (x.Exit == nil) == (y.Exit == nil) {
				return y.StartedAt.Compare(x.StartedAt)
			}
			if x.Exit == nil {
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
		a.displayShells()
	})
}

func shellAction(sh protocol.SessionShell) keymap.Action {
	if sh.Exit == nil {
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
		if _, ok := d.picker.Filter().PresentedCurrent(); ok {
			d.picker.Filter().Do(base.Activate)
		}
	case stopShell, releaseShell:
		d.confirm(action)
	}
}

func (d *shellCatalog) footer(theme kit.Theme, glyphs kit.Glyphs) scene.Element {
	type panel struct {
		id       string
		controls []footerControl
	}
	var shown scene.Snapshot[panel]
	return scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) {
			width, _ := frame.Size()
			sh, selected := d.picker.Current()
			bar := panel{id: sh.ID}
			x := 0
			add := func(action keymap.Action, key, label string) {
				line := append(text.Of(key, theme.Accent), text.Of(" "+label, theme.Muted)...)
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
					message = "Reading session shells" + glyphs.Ellipsis
				} else if d.runningOnly && d.running() == 0 {
					message = "No running shells"
				}
				line := text.Of(message, theme.Subtle).Truncate(width, glyphs.Ellipsis)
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
			filter := d.picker.Filter()
			count := fmt.Sprintf("%d/%d", filter.Matched(), filter.Len())
			if x+len(count) <= width && filter.Len() > 0 {
				frame.Text(width-len(count), 0, count, theme.Subtle)
			}
			shown.Stage(frame, bar)
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) {
				return event.Result(false)
			}
			bar, ok := event.Read(&shown)
			sh, _ := d.picker.Current()
			if ok && sh.ID == bar.id && d.dialog.Foreground() {
				for _, control := range bar.controls {
					if mouse.Pos.In(control.area) {
						d.do(control.action)
						break
					}
				}
			}
			return event.Result(true)
		},
	})
}
